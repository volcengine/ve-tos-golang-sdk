package tests

import (
	"bytes"
	"context"
	"fmt"
	"io/ioutil"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

type inputReuseEventFunc func(*tos.DownloadEvent)

func (f inputReuseEventFunc) EventChange(e *tos.DownloadEvent) { f(e) }

type inputReuseDownloadListener struct {
	cancel    context.CancelFunc
	completed []int
	tempFile  string
	partErr   error
}

func (l *inputReuseDownloadListener) DataTransferStatusChange(s *tos.DataTransferStatus) {
	if s.Type == enum.DataTransferRW && s.ConsumedBytes > tos.MinPartSize && s.ConsumedBytes < s.TotalBytes {
		l.cancel()
	}
}

func (l *inputReuseDownloadListener) EventChange(e *tos.DownloadEvent) {
	switch e.Type {
	case enum.DownloadEventDownloadPartSucceed:
		l.completed = append(l.completed, e.DowloadPartInfo.PartNumber)
		l.tempFile = *e.TempFilePath
	case enum.DownloadEventDownloadPartFailed:
		l.partErr = e.Err
	}
}

func TestDownloadFileInputReuse(t *testing.T) {
	bucket := generateBucketName("download-input-reuse")
	client := newTestEnv(t).prepareClient(bucket, tos.WithEnableCRC(true))
	defer client.Close()
	defer cleanBucket(t, client, bucket)

	ctx := context.Background()
	put := func(key string, first, second byte) []byte {
		data := append(bytes.Repeat([]byte{first}, tos.MinPartSize), bytes.Repeat([]byte{second}, tos.MinPartSize)...)
		_, err := client.PutObjectV2(ctx, &tos.PutObjectV2Input{
			PutObjectBasicInput: tos.PutObjectBasicInput{Bucket: bucket, Key: key},
			Content:             bytes.NewReader(data),
		})
		require.NoError(t, err)
		return data
	}
	a := put("a", 1, 2)
	put("b", 3, 4)
	dir, err := ioutil.TempDir("", "download-input-reuse")
	require.NoError(t, err)
	defer os.RemoveAll(dir)

	newInput := func(target string) *tos.DownloadFileInput {
		return &tos.DownloadFileInput{
			HeadObjectV2Input: tos.HeadObjectV2Input{Bucket: bucket, Key: "a"},
			FilePath:          filepath.Join(dir, target),
			PartSize:          tos.MinPartSize,
			TaskNum:           1,
		}
	}
	interrupt := func(t *testing.T, in *tos.DownloadFileInput) string {
		t.Helper()
		cancelCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		listener := &inputReuseDownloadListener{cancel: cancel}
		in.DownloadEventListener, in.DataTransferListener = listener, listener
		_, err := client.DownloadFile(cancelCtx, in)
		in.DownloadEventListener, in.DataTransferListener = nil, nil
		require.Error(t, err)
		require.ErrorIs(t, listener.partErr, context.Canceled)
		require.Equal(t, []int{1}, listener.completed)
		return listener.tempFile
	}

	for _, mode := range []string{"explicit", "default", "directory"} {
		t.Run("switch objects/"+mode, func(t *testing.T) {
			in := newInput("target-" + mode)
			in.EnableCheckpoint = true
			checkpointDir := dir
			if mode == "directory" {
				checkpointDir = filepath.Join(dir, "checkpoints")
				require.NoError(t, os.Mkdir(checkpointDir, 0700))
				in.CheckpointFile = checkpointDir
			}
			selectKey := func(key string) {
				in.Key = key
				if mode == "explicit" {
					in.CheckpointFile = filepath.Join(checkpointDir, key+".download")
				}
			}
			selectKey("a")
			tempA := interrupt(t, in)
			cpA := in.CheckpointFile
			selectKey("b")
			tempB := interrupt(t, in)
			cpB := in.CheckpointFile
			require.NotEqual(t, tempA, tempB)
			require.NotEqual(t, cpA, cpB)
			require.Equal(t, checkpointDir, filepath.Dir(cpA))
			require.Equal(t, checkpointDir, filepath.Dir(cpB))
			for _, path := range []string{tempA, tempB, cpA, cpB} {
				require.FileExists(t, path)
			}

			selectKey("a")
			wantRange := fmt.Sprintf("bytes=%d-%d", tos.MinPartSize, len(a)-1)
			var rangeCount int32
			retryCtx := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
				WroteHeaderField: func(name string, values []string) {
					if strings.EqualFold(name, "Range") {
						atomic.AddInt32(&rangeCount, 1)
						t.Logf("retry GET Range=%v", values)
						if len(values) != 1 || values[0] != wantRange {
							t.Errorf("got Range %v, want %s", values, wantRange)
						}
					}
				},
			})
			out, err := client.DownloadFile(retryCtx, in)
			require.NoError(t, err)
			require.True(t, atomic.LoadInt32(&rangeCount) > 0, "no Range GET observed")
			got, err := ioutil.ReadFile(in.FilePath)
			require.NoError(t, err)
			require.True(t, bytes.Equal(a, got), "resumed A contains incorrect data")
			diskCRC := getCrc(got)
			require.Equal(t, getCrc(a), diskCRC)
			require.Equal(t, out.HashCrc64ecma, diskCRC)
			require.FileExists(t, tempB)
			require.FileExists(t, cpB)
			t.Logf("retry GET requests=%d, HEAD RequestID=%s, verified %d bytes, CRC64 ECMA=%d",
				atomic.LoadInt32(&rangeCount), out.RequestID, len(got), diskCRC)
		})
	}

	t.Run("checkpoint directory removed or replaced", func(t *testing.T) {
		in := newInput("directory-retry")
		checkpointDir := filepath.Join(dir, "directory-selector")
		require.NoError(t, os.Mkdir(checkpointDir, 0700))
		in.EnableCheckpoint, in.CheckpointFile = true, checkpointDir
		interrupt(t, in)
		resolved := in.CheckpointFile
		require.Equal(t, checkpointDir, filepath.Dir(resolved))
		require.NoError(t, os.Rename(checkpointDir, checkpointDir+".original"))

		contents := []byte("unrelated file")
		require.NoError(t, ioutil.WriteFile(checkpointDir, contents, 0600))
		_, err := client.DownloadFile(ctx, in)
		require.Error(t, err)
		got, err := ioutil.ReadFile(checkpointDir)
		require.NoError(t, err)
		require.Equal(t, contents, got)

		require.NoError(t, os.Remove(checkpointDir))
		_, err = client.DownloadFile(ctx, in)
		require.NoError(t, err)
		require.DirExists(t, checkpointDir)
		require.Equal(t, resolved, in.CheckpointFile)
		got, err = ioutil.ReadFile(in.FilePath)
		require.NoError(t, err)
		require.True(t, bytes.Equal(a, got))
	})

	t.Run("retry after checkpoint write failure", func(t *testing.T) {
		in := newInput("retry-write")
		in.EnableCheckpoint = true
		checkpointDir := filepath.Join(dir, "write-failure")
		in.CheckpointFile = filepath.Join(checkpointDir, "target.download")
		moved := checkpointDir + ".moved"
		in.DownloadEventListener = inputReuseEventFunc(func(e *tos.DownloadEvent) {
			if e.Type == enum.DownloadEventCreateTempFileSucceed {
				// The empty checkpoint exists; make only its first write fail.
				require.NoError(t, os.Rename(checkpointDir, moved))
			}
		})
		_, err := client.DownloadFile(ctx, in)
		var clientErr *tos.TosClientError
		require.ErrorAs(t, err, &clientErr)
		var pathErr *os.PathError
		require.ErrorAs(t, clientErr.Cause, &pathErr)
		require.Equal(t, in.CheckpointFile, pathErr.Path)
		require.True(t, os.IsNotExist(pathErr))

		require.NoError(t, os.Rename(moved, checkpointDir))
		in.DownloadEventListener = nil
		_, err = client.DownloadFile(ctx, in)
		require.NoError(t, err)
		got, err := ioutil.ReadFile(in.FilePath)
		require.NoError(t, err)
		require.True(t, bytes.Equal(a, got))
		files, err := filepath.Glob(in.FilePath + ".temp.*")
		require.NoError(t, err)
		require.Empty(t, files)
	})

	t.Run("retry same object without checkpoint", func(t *testing.T) {
		in := newInput("plain")
		for i := 0; i < 3; i++ {
			temp := interrupt(t, in)
			files, err := filepath.Glob(in.FilePath + ".temp.*")
			require.NoError(t, err)
			require.Equal(t, []string{temp}, files)
			t.Logf("attempt %d interrupted, temp files=%d", i+1, len(files))
		}
		_, err := client.DownloadFile(ctx, in)
		require.NoError(t, err)
		got, err := ioutil.ReadFile(in.FilePath)
		require.NoError(t, err)
		require.True(t, bytes.Equal(a, got), "downloaded bytes differ")
		files, err := filepath.Glob(in.FilePath + ".temp.*")
		require.NoError(t, err)
		require.Empty(t, files)
		t.Logf("retry succeeded, temp files=%d", len(files))
	})
}
