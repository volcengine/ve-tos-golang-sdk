package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

type downloadResumeListener struct {
	cancel    context.CancelFunc
	tempFile  string
	completed []int
	partErr   error
}

func (l *downloadResumeListener) EventChange(e *tos.DownloadEvent) {
	switch e.Type {
	case enum.DownloadEventDownloadPartSucceed:
		l.tempFile = *e.TempFilePath
		l.completed = append(l.completed, e.DowloadPartInfo.PartNumber)
	case enum.DownloadEventDownloadPartFailed:
		l.partErr = e.Err
	}
}

func (l *downloadResumeListener) DataTransferStatusChange(s *tos.DataTransferStatus) {
	if s.Type == enum.DataTransferRW && s.ConsumedBytes > tos.MinPartSize && s.ConsumedBytes < s.TotalBytes {
		l.cancel()
	}
}

func TestDownloadFileResumesAfterPartReadError(t *testing.T) {
	bucket := generateBucketName("download-resume")
	client := newTestEnv(t).prepareClient(bucket, tos.WithEnableCRC(true))
	defer client.Close()
	defer cleanBucket(t, client, bucket)

	ctx := context.Background()
	key := "two-parts"
	data := append(bytes.Repeat([]byte{'a'}, tos.MinPartSize), bytes.Repeat([]byte{'b'}, tos.MinPartSize)...)
	_, err := client.PutObjectV2(ctx, &tos.PutObjectV2Input{
		PutObjectBasicInput: tos.PutObjectBasicInput{Bucket: bucket, Key: key},
		Content:             bytes.NewReader(data),
	})
	require.NoError(t, err)

	for _, tc := range []struct {
		name              string
		removeTemp        bool
		truncateTemp      bool
		legacy            bool
		partialCheckpoint bool
		readOnlyDir       bool
		corrupt           bool
		interruptUpgrade  bool
		wantParts         []int
	}{
		{name: "temporary file present", wantParts: []int{2}},
		{name: "temporary file missing", removeTemp: true, wantParts: []int{1, 2}},
		{name: "temporary file shorter than completed part", truncateTemp: true, wantParts: []int{1, 2}},
		{name: "legacy checkpoint", legacy: true, wantParts: []int{1, 2}},
		{name: "legacy checkpoint with wrong bytes", legacy: true, corrupt: true, wantParts: []int{1, 2}},
		{name: "legacy checkpoint in read-only directory", legacy: true, readOnlyDir: true, corrupt: true, wantParts: []int{1, 2}},
		{name: "partially written checkpoint", partialCheckpoint: true, corrupt: true, wantParts: []int{1, 2}},
		{name: "partially written checkpoint in read-only directory", partialCheckpoint: true, readOnlyDir: true, corrupt: true, wantParts: []int{1, 2}},
		{name: "interrupted legacy restart", legacy: true, corrupt: true, interruptUpgrade: true, wantParts: []int{2}},
		{name: "damaged current checkpoint temp", corrupt: true, wantParts: []int{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := ioutil.TempDir("", "download-resume")
			require.NoError(t, err)
			defer os.RemoveAll(dir)
			checkpointDir := filepath.Join(dir, "checkpoints")
			input := tos.DownloadFileInput{
				HeadObjectV2Input: tos.HeadObjectV2Input{Bucket: bucket, Key: key},
				FilePath:          filepath.Join(dir, "target"),
				EnableCheckpoint:  true,
				CheckpointFile:    filepath.Join(checkpointDir, "target.download"),
				PartSize:          tos.MinPartSize,
				TaskNum:           1,
			}

			requestCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			first := input
			interrupted := &downloadResumeListener{cancel: cancel}
			first.DownloadEventListener, first.DataTransferListener = interrupted, interrupted
			_, err = client.DownloadFile(requestCtx, &first)
			require.Error(t, err)
			require.ErrorIs(t, interrupted.partErr, context.Canceled)
			require.Equal(t, []int{1}, interrupted.completed)
			require.FileExists(t, input.CheckpointFile)
			require.FileExists(t, interrupted.tempFile)
			if tc.removeTemp {
				require.NoError(t, os.Remove(interrupted.tempFile))
			}
			if tc.truncateTemp {
				require.NoError(t, os.Truncate(interrupted.tempFile, tos.MinPartSize-1))
			}

			if tc.legacy {
				raw, err := ioutil.ReadFile(input.CheckpointFile)
				require.NoError(t, err)
				var record map[string]json.RawMessage
				require.NoError(t, json.Unmarshal(raw, &record))
				require.Contains(t, record, "FormatVersion")
				delete(record, "FormatVersion")
				raw, err = json.Marshal(record)
				require.NoError(t, err)
				require.NoError(t, ioutil.WriteFile(input.CheckpointFile, raw, 0600))
			}
			if tc.partialCheckpoint {
				// Leave the prefix that would survive an interrupted in-place write.
				info, err := os.Stat(input.CheckpointFile)
				require.NoError(t, err)
				require.NoError(t, os.Truncate(input.CheckpointFile, info.Size()/2))
			}
			if tc.readOnlyDir {
				require.NoError(t, os.Chmod(checkpointDir, 0555))
				defer func() { assert.NoError(t, os.Chmod(checkpointDir, 0700)) }()
				probe, err := ioutil.TempFile(checkpointDir, "permission-probe-")
				if err == nil {
					require.NoError(t, probe.Close())
					t.Skip("process can create files in a directory with mode 0555")
				}
				require.True(t, os.IsPermission(err), "checking directory permissions: %v", err)
			}
			if tc.corrupt {
				f, err := os.OpenFile(interrupted.tempFile, os.O_WRONLY, 0)
				require.NoError(t, err)
				_, err = f.WriteAt([]byte("wrong first part"), 0)
				require.NoError(t, err)
				require.NoError(t, f.Close())
			}
			discardProgress := tc.legacy || tc.partialCheckpoint
			if tc.corrupt && !discardProgress {
				previous := []byte("existing destination")
				require.NoError(t, ioutil.WriteFile(input.FilePath, previous, 0600))
				_, err = client.DownloadFile(ctx, &input)
				require.Error(t, err)
				require.Contains(t, err.Error(), "size or CRC64 mismatch")
				got, err := ioutil.ReadFile(input.FilePath)
				require.NoError(t, err)
				require.Equal(t, previous, got)
			}
			var original []byte
			if discardProgress {
				original, err = ioutil.ReadFile(interrupted.tempFile)
				require.NoError(t, err)
			}

			if tc.interruptUpgrade {
				upgrade := input
				upgradeCtx, stop := context.WithCancel(ctx)
				defer stop()
				listener := &downloadResumeListener{cancel: stop}
				upgrade.DownloadEventListener, upgrade.DataTransferListener = listener, listener
				_, err = client.DownloadFile(upgradeCtx, &upgrade)
				require.Error(t, err)
				require.ErrorIs(t, listener.partErr, context.Canceled)
				require.Equal(t, []int{1}, listener.completed)
				require.NotEqual(t, interrupted.tempFile, listener.tempFile)
			}

			var rangeMu sync.Mutex
			sentRanges := make(map[string]bool)
			retryCtx := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
				WroteHeaderField: func(name string, values []string) {
					if strings.EqualFold(name, "Range") {
						rangeMu.Lock()
						for _, value := range values {
							sentRanges[value] = true
						}
						rangeMu.Unlock()
						t.Logf("retry GET Range=%v", values)
					}
				},
			})
			resumed := &downloadResumeListener{}
			input.DownloadEventListener = resumed
			_, err = client.DownloadFile(retryCtx, &input)
			require.NoError(t, err)
			require.Equal(t, tc.wantParts, resumed.completed)
			wantRanges := make(map[string]bool)
			for _, part := range tc.wantParts {
				wantRanges[fmt.Sprintf("bytes=%d-%d", (part-1)*tos.MinPartSize, part*tos.MinPartSize-1)] = true
			}
			rangeMu.Lock()
			assert.Equal(t, wantRanges, sentRanges)
			rangeMu.Unlock()
			got, err := ioutil.ReadFile(input.FilePath)
			require.NoError(t, err)
			require.True(t, bytes.Equal(data, got), "downloaded bytes differ")
			if tc.truncateTemp {
				require.NotEqual(t, interrupted.tempFile, resumed.tempFile)
				require.NoFileExists(t, interrupted.tempFile)
			}
			if discardProgress {
				require.NotEqual(t, interrupted.tempFile, resumed.tempFile)
				stillShared, err := ioutil.ReadFile(interrupted.tempFile)
				require.NoError(t, err)
				require.True(t, bytes.Equal(original, stillShared), "old temp may belong to another checkpoint")
			}
		})
	}
}
