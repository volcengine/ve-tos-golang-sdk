package tos

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/crc64"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

const downloadCheckpointVersion = 1

func getDownloadCheckpoint(input *DownloadFileInput, init func() (*downloadCheckpoint, error), output *HeadObjectV2Output) (*downloadCheckpoint, error) {
	if !input.EnableCheckpoint {
		return init()
	}

	checkpointPath := input.CheckpointFile
	var saved downloadCheckpoint
	data, err := ioutil.ReadFile(checkpointPath)
	if err != nil && !os.IsNotExist(err) {
		return nil, newTosClientError(err.Error(), err)
	}
	// Older SDKs could save two objects' progress against the same temp file.
	// Never reuse or remove that file, even when its object metadata matches.
	var replaceCheckpoint bool
	var truncatedTemp string
	if err == nil {
		decodeErr := json.Unmarshal(data, &saved)
		replaceCheckpoint = decodeErr != nil || saved.FormatVersion != downloadCheckpointVersion
	}
	valid := saved.Valid(input, output)
	if !replaceCheckpoint && valid && isDownloadTempFile(saved.TempFilePath, input.filePath) {
		info, statErr := os.Lstat(saved.TempFilePath)
		if statErr == nil && info.Mode().IsRegular() {
			if saved.completedPartsFit(info.Size()) {
				input.tempFile = saved.TempFilePath
				saved.checkpointPath = checkpointPath
				saved.resumed = true
				return &saved, nil
			}
			truncatedTemp = saved.TempFilePath
			replaceCheckpoint = true
		}
		if statErr != nil && !os.IsNotExist(statErr) {
			return nil, newTosClientError("tos: failed to check temporary file while resuming download: "+statErr.Error(), statErr)
		}
	}
	if replaceCheckpoint || valid {
		input.tempFile = ""
		input.lastDownload.tempPath = ""
		input.lastDownload.interrupted = false
	}

	if err := checkAndCreateDir(checkpointPath); err != nil {
		return nil, newTosClientError(err.Error(), err)
	}
	if !replaceCheckpoint {
		file, err := os.Create(checkpointPath)
		if err != nil {
			return nil, newTosClientError(err.Error(), err)
		}
		_ = file.Close()
	}

	fresh := input.tempFile == "" || input.lastDownload.interrupted
	checkpoint, err := init()
	if err != nil {
		return nil, err
	}

	if replaceCheckpoint {
		err = checkpoint.replaceOldFile()
	} else {
		err = checkpoint.WriteToFile()
	}
	if err != nil {
		if fresh {
			_ = os.Remove(input.tempFile)
		}
		return nil, err
	}

	if truncatedTemp != "" && truncatedTemp != checkpoint.TempFilePath {
		// The new checkpoint now names its replacement file.
		_ = os.Remove(truncatedTemp)
	}
	return checkpoint, nil
}

func (c *downloadCheckpoint) completedPartsFit(fileSize int64) bool {
	for _, part := range c.PartsInfo {
		// RangeEnd is the byte offset of the last byte in the part.
		if part.IsCompleted && part.RangeEnd >= fileSize {
			return false
		}
	}
	return true
}

// The replacement points to a fresh data file with no completed parts.
func (c *downloadCheckpoint) replaceOldFile() error {
	info, err := os.Stat(c.checkpointPath)
	if err != nil {
		return newTosClientError(err.Error(), err)
	}
	f, err := ioutil.TempFile(filepath.Dir(c.checkpointPath), ".tos-checkpoint-*")
	if os.IsPermission(err) {
		// The existing checkpoint may be writable even when its directory
		// forbids new files. An interrupted rewrite will restart the download.
		return c.WriteToFile()
	}
	if err != nil {
		return newTosClientError(err.Error(), err)
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(c)
	if err == nil {
		err = f.Chmod(info.Mode().Perm())
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), c.checkpointPath)
	}
	if err != nil {
		return newTosClientError(err.Error(), err)
	}
	return nil
}

func (cli *ClientV2) DownloadFile(ctx context.Context, input *DownloadFileInput) (*DownloadFileOutput, error) {
	err := validateDownloadInput(input, cli.isCustomDomain)
	if err != nil {
		return nil, err
	}
	headOutput, err := cli.HeadObjectV2(ctx, &input.HeadObjectV2Input)
	if err != nil {
		return nil, err
	}

	needDownload, err := parseDownloadFilePath(input)
	if err != nil {
		return nil, err
	}
	if !needDownload {
		return &DownloadFileOutput{*headOutput}, nil
	}

	// Listeners, workers and cancellation may outlive this call.
	transfer := *input
	transfer.CheckpointFile = transfer.lastDownload.checkpoint
	input = &transfer
	event := downloadEvent{input: input}
	init := func() (*downloadCheckpoint, error) {
		err := createDownloadTempFile(input, event)
		if err != nil {
			return nil, err
		}
		return initDownloadCheckpoint(input, headOutput)
	}
	checkpoint, err := getDownloadCheckpoint(input, init, headOutput)
	if err != nil {
		// Setup may fail before we can replace the previous attempt's file.
		state := input.lastDownload
		state.retain(state.tempPath, state.interrupted)
		return nil, err
	}
	cleaner := func() {
		if atomic.SwapUint32(&input.lastDownload.tempOwnership, tempReleased) != tempReleased {
			_ = os.Remove(checkpoint.checkpointPath)
			_ = os.Remove(input.tempFile)
		}
	}
	bindCancelHookWithCleaner(input.CancelHook, cleaner)
	return cli.downloadFile(ctx, headOutput, checkpoint, input, event)
}

// loadCheckPoint reads an upload or copy checkpoint.
// checkpoint must be a pointer
func loadCheckPoint(path string, checkpoint interface{}) {
	contents, err := ioutil.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return
	}
	if len(contents) == 0 {
		return
	}
	json.Unmarshal(contents, &checkpoint)
}
func isDir(filePath string) bool {
	stat, err := os.Stat(filePath)
	if err != nil {
		_, fileName := filepath.Split(filePath)
		return fileName == ""
	}
	return stat.IsDir()
}

// if file is a directory, append suffix to it to make a file name
func withSuffixIfDir(filePath string, suffix string) string {
	if isDir(filePath) {
		return filepath.Clean(filepath.Join(filePath, suffix))
	}
	return filePath
}

func getDownloadCheckPointPath(checkpointPath, filePath, bucket, key, versionId string, knownDirectory bool) string {
	fileName := strings.Join([]string{filepath.Base(filePath), checkpointPathMd5(bucket, key, versionId), "download"}, ".")
	if len(checkpointPath) == 0 {
		dirName := filepath.Dir(filePath)
		return filepath.Clean(filepath.Join(dirName, fileName))
	}
	if knownDirectory {
		return filepath.Join(checkpointPath, fileName)
	}
	return withSuffixIfDir(checkpointPath, fileName)
}

func checkpointPathMd5(bucket string, key string, versionId string) string {
	var data []byte
	if versionId != "" {
		data = []byte(strings.Join([]string{bucket, key, versionId}, "."))
	} else {
		data = []byte(strings.Join([]string{bucket, key}, "."))

	}
	r := md5.Sum(data)
	return base64.URLEncoding.EncodeToString(r[:])
}

type downloadFileIdentity struct {
	bucket, key, versionID  string
	destination, checkpoint string
}

// A failed call may leave a scratch file for the next retry.
type downloadFileState struct {
	downloadFileIdentity
	checkpointArgument string
	returnedCheckpoint string
	tempPath           string
	tempOwnership      uint32
	interrupted        bool // workers may still have the old file open
}

const (
	tempOwned uint32 = iota
	tempReusable
	tempReleased
)

func (s *downloadFileState) retain(path string, interrupted bool) {
	// Legacy checkpoints can name target.temp or an arbitrary path. Only
	// SDK-generated scratch names may be truncated or retired on a restart.
	if isDownloadTempFile(path, s.destination) {
		s.tempPath = path
		s.interrupted = interrupted
		atomic.CompareAndSwapUint32(&s.tempOwnership, tempOwned, tempReusable)
	}
}

func parseDownloadFilePath(input *DownloadFileInput) (needDownloadFile bool, err error) {
	input.filePath = input.FilePath
	inputFile := input.filePath
	isDirRes := isDir(input.filePath)
	if isDirRes {
		input.filePath = filepath.Clean(filepath.Join(input.filePath, input.Key))
	}

	previous := input.lastDownload
	argument := input.CheckpointFile
	knownDirectory := false
	// The public field contains the resolved name after a call. Retain the
	// original directory (or empty default) when the caller switches objects.
	if previous != nil && argument == previous.returnedCheckpoint {
		argument = previous.checkpointArgument
		knownDirectory = argument != "" && argument != previous.returnedCheckpoint
	}
	id := downloadFileIdentity{
		bucket: input.Bucket, key: input.Key, versionID: input.VersionID,
		destination: input.filePath,
	}
	if input.EnableCheckpoint {
		id.checkpoint = getDownloadCheckPointPath(argument, input.filePath, input.Bucket, input.Key, input.VersionID, knownDirectory)
		input.CheckpointFile = id.checkpoint
	}
	input.lastDownload = &downloadFileState{
		downloadFileIdentity: id, checkpointArgument: argument,
		returnedCheckpoint: input.CheckpointFile,
	}
	if isDirRes && strings.HasSuffix(input.Key, "/") {
		err := os.MkdirAll(filepath.Join(inputFile, input.Key), os.ModePerm)
		if err != nil {
			return false, InvalidFilePath.withCause(err)
		}
		return false, nil
	}

	input.tempFile = ""
	if previous != nil {
		// A checkpoint owns its partial data. Without a checkpoint, downloads
		// to the same destination restart from byte zero and can share scratch.
		sameScratch := previous.downloadFileIdentity == id ||
			(previous.checkpoint == "" && id.checkpoint == "" && previous.destination == id.destination)
		if sameScratch && atomic.CompareAndSwapUint32(&previous.tempOwnership, tempReusable, tempReleased) {
			input.tempFile = previous.tempPath
			input.lastDownload.tempPath = previous.tempPath
			input.lastDownload.interrupted = previous.interrupted
		}
	}

	return true, nil

}

func validateDownloadInput(input *DownloadFileInput, isCustomDomain bool) error {
	if err := isValidNames(input.Bucket, input.Key, isCustomDomain); err != nil {
		return err
	}

	if input.PartSize == 0 {
		input.PartSize = DefaultPartSize
	}
	if input.PartSize < MinPartSize || input.PartSize > MaxPartSize {
		return newTosClientError("The input part size is invalid, please set it range from 5MB to 5GB", nil)
	}

	if input.TaskNum < 1 {
		input.TaskNum = 1
	}
	if input.TaskNum > 1000 {
		input.TaskNum = 1000
	}
	return nil
}

func initDownloadCheckpoint(input *DownloadFileInput, headOutput *HeadObjectV2Output) (*downloadCheckpoint, error) {

	contentLength := headOutput.ContentLength
	if headOutput.SymlinkTargetSize != 0 {
		contentLength = headOutput.SymlinkTargetSize
	}
	partsNum := contentLength / input.PartSize
	remainder := contentLength % input.PartSize
	if remainder != 0 {
		partsNum++
	}
	parts := make([]downloadPartInfo, partsNum)
	for i := int64(0); i < partsNum; i++ {
		parts[i] = downloadPartInfo{
			PartNumber: int(i + 1),
			RangeStart: i * input.PartSize,
			RangeEnd:   (i+1)*input.PartSize - 1,
		}
	}
	if remainder != 0 {
		parts[partsNum-1].RangeEnd = (partsNum-1)*input.PartSize + remainder - 1
	}
	return &downloadCheckpoint{
		FormatVersion:     downloadCheckpointVersion,
		checkpointPath:    input.CheckpointFile,
		Bucket:            input.Bucket,
		Key:               input.Key,
		VersionID:         input.VersionID,
		PartSize:          input.PartSize,
		IfMatch:           input.IfMatch,
		IfModifiedSince:   input.IfModifiedSince,
		IfNoneMatch:       input.IfNoneMatch,
		IfUnmodifiedSince: input.IfUnmodifiedSince,
		SSECAlgorithm:     input.SSECAlgorithm,
		SSECKeyMD5:        input.SSECKeyMD5,
		ObjectInfo: objectInfo{
			Etag:          headOutput.ETag,
			HashCrc64ecma: headOutput.HashCrc64ecma,
			LastModified:  headOutput.LastModified,
			ObjectSize:    contentLength,
		},
		FileInfo: downloadFileInfo{
			FilePath:     input.filePath,
			TempFilePath: input.tempFile,
		},
		PartsInfo:    parts,
		TempFilePath: input.tempFile,
	}, nil
}

func checkAndCreateDir(filePath string) error {
	dir := filepath.Dir(filePath)
	stat, err := os.Stat(dir)
	if err != nil {
		err = os.MkdirAll(dir, os.ModePerm)
		if err != nil {
			return err
		}
	} else if !stat.IsDir() {
		return fmt.Errorf("dir name same as file name. ")
	}
	return nil
}

func isDownloadTempFile(path, destination string) bool {
	suffix := strings.TrimPrefix(path, destination+TempFileSuffix+".")
	if suffix == path {
		return false
	}
	_, err := strconv.ParseInt(suffix, 10, 64)
	return err == nil
}

func newDownloadTempFilePath(filePath string) string {
	return filePath + TempFileSuffix + "." + strconv.FormatInt(time.Now().UnixNano(), 10)
}

func openDownloadTempFile(input *DownloadFileInput, fresh bool) (*os.File, error) {
	if !fresh {
		return os.Create(input.tempFile)
	}
	for {
		// Match os.Create permissions, subject to the caller's umask.
		file, err := os.OpenFile(input.tempFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666) // #nosec G302
		if !os.IsExist(err) {
			return file, err
		}
		input.tempFile = newDownloadTempFilePath(input.filePath)
	}
}

func createDownloadTempFile(input *DownloadFileInput, event downloadEvent) error {
	// After Cancel(false), workers can still open the old path. Give the
	// retry a new name, then unlink the old file once the new one exists.
	previous := input.tempFile
	fresh := previous == "" || input.lastDownload.interrupted
	if fresh {
		input.tempFile = newDownloadTempFilePath(input.filePath)
	}
	wrapErr := func(err error) error {
		event.postDownloadEvent(&DownloadEvent{
			Type:           enum.DownloadEventCreateTempFileFailed,
			Bucket:         input.Bucket,
			Key:            input.Key,
			VersionID:      input.VersionID,
			FilePath:       input.filePath,
			TempFilePath:   &input.tempFile,
			CheckpointFile: &input.CheckpointFile,
		})
		return newTosClientError("tos: create temp file failed.", err)
	}

	err := checkAndCreateDir(input.tempFile)
	if err != nil {
		return wrapErr(err)
	}
	file, err := openDownloadTempFile(input, fresh)
	if err != nil {
		return wrapErr(err)
	}
	_ = file.Close()
	if fresh && previous != "" {
		if err := os.Remove(previous); err != nil && !os.IsNotExist(err) {
			_ = os.Remove(input.tempFile)
			return wrapErr(err)
		}
		input.lastDownload.tempPath = ""
	}
	event.postDownloadEvent(&DownloadEvent{
		Type:           enum.DownloadEventCreateTempFileSucceed,
		Bucket:         input.Bucket,
		Key:            input.Key,
		VersionID:      input.VersionID,
		FilePath:       input.filePath,
		TempFilePath:   &input.tempFile,
		CheckpointFile: &input.CheckpointFile,
	})
	return nil
}

func getDownloadTasks(cli *ClientV2, ctx context.Context, headOutput *HeadObjectV2Output,
	checkpoint *downloadCheckpoint, input *DownloadFileInput) []task {
	tasks := make([]task, 0)
	consumed := int64(0)
	subtotal := int64(0)
	for _, part := range checkpoint.PartsInfo {
		if !part.IsCompleted {
			tasks = append(tasks, &downloadTask{
				cli:         cli,
				ctx:         ctx,
				input:       input,
				output:      headOutput,
				partNumber:  part.PartNumber,
				rangeStart:  part.RangeStart,
				rangeEnd:    part.RangeEnd,
				consumed:    &consumed,
				subtotal:    &subtotal,
				total:       checkpoint.ObjectInfo.ObjectSize,
				enableCRC64: cli.enableCRC || input.EnableCheckpoint, // retain a checksum for disk verification
			})
		} else {
			consumed += part.RangeEnd - part.RangeStart + 1
		}
	}
	return tasks
}

func (d downloadEvent) newDownloadEvent() *DownloadEvent {
	return &DownloadEvent{
		Bucket:         d.input.Bucket,
		Key:            d.input.Key,
		VersionID:      d.input.VersionID,
		FilePath:       d.input.filePath,
		CheckpointFile: &d.input.CheckpointFile,
		TempFilePath:   &d.input.tempFile,
	}
}

func (d downloadEvent) newDownloadPartSucceedEvent(part downloadPartInfo) *DownloadEvent {
	event := d.newSucceedEvent(enum.DownloadEventDownloadPartSucceed)
	event.DowloadPartInfo = &DownloadPartInfo{
		PartNumber: part.PartNumber,
		RangeStart: part.RangeStart,
		RangeEnd:   part.RangeEnd,
	}
	return event
}

func (d downloadEvent) newSucceedEvent(eventType enum.DownloadEventType) *DownloadEvent {
	event := d.newDownloadEvent()
	event.Type = eventType
	return event
}

func (d downloadEvent) newFailedEvent(err error, eventType enum.DownloadEventType) *DownloadEvent {
	event := d.newDownloadEvent()
	event.Type = eventType
	event.Err = err
	return event
}

func (d downloadEvent) postDownloadEvent(event *DownloadEvent) {
	if d.input.DownloadEventListener != nil {
		d.input.DownloadEventListener.EventChange(event)
	}
}

func (cli *ClientV2) downloadFile(ctx context.Context,
	headOutput *HeadObjectV2Output, checkpoint *downloadCheckpoint, input *DownloadFileInput, event downloadEvent) (output *DownloadFileOutput, err error) {
	// prepare tasks
	start := time.Now()
	tasks := getDownloadTasks(cli, ctx, headOutput, checkpoint, input)
	routinesNum := min(input.TaskNum, len(tasks))
	cancelHandle := getCancelHandle(input.CancelHook)
	tg := newTaskGroup(cancelHandle, routinesNum, checkpoint, event, input.EnableCheckpoint, tasks)
	tg.RunWorker()
	// start adding tasks
	postDataTransferStatus(input.DataTransferListener, &DataTransferStatus{
		Type: enum.DataTransferStarted,
	})
	tg.Scheduler()
	success, err := tg.Wait()
	if err != nil {
		atomic.StoreUint32(&input.lastDownload.tempOwnership, tempReleased)
		_ = os.Remove(input.tempFile)
		return nil, err
	}

	defer func() {
		if err == nil {
			// A completed transfer has no temporary files left to cancel.
			atomic.StoreUint32(&input.lastDownload.tempOwnership, tempReleased)
			return
		}
		select {
		case <-cancelHandle:
			input.lastDownload.retain(input.tempFile, true)
		default:
			input.lastDownload.retain(input.tempFile, false)
		}
	}()

	if success < len(tasks) {
		return nil, newTosClientError("tos: some download task failed.", nil)
	}
	if checkpoint.resumed {
		// A checkpoint checksum describes the original transfer. Verify the
		// actual bytes before publishing a file that contained saved ranges.
		want := headOutput.HashCrc64ecma
		if want == 0 {
			want = combineCRCInDownload(checkpoint.PartsInfo)
		}
		valid, err := verifyDownloadTempFile(input.tempFile, checkpoint.ObjectInfo.ObjectSize, want)
		if err != nil {
			return nil, err
		}
		if !valid {
			if err := os.Remove(input.tempFile); err != nil && !os.IsNotExist(err) {
				return nil, newTosClientError("tos: could not discard corrupt download temp file: "+err.Error(), err)
			}
			atomic.StoreUint32(&input.lastDownload.tempOwnership, tempReleased)
			return nil, newTosClientError("tos: resumed file size or CRC64 mismatch; retry to download all parts", nil)
		}
	} else if cli.enableCRC && headOutput.HashCrc64ecma != 0 && combineCRCInDownload(checkpoint.PartsInfo) != headOutput.HashCrc64ecma {
		return nil, newTosClientError("tos: crc of entire file mismatch.", nil)
	}
	err = os.Rename(input.tempFile, input.filePath)
	if err != nil {
		event.postDownloadEvent(event.newFailedEvent(err, enum.DownloadEventRenameTempFileFailed))
		return nil, err
	}

	cli.printGetObjectSlowLog(&headOutput.RequestID, int(headOutput.ContentLength), headOutput.StatusCode, start)
	event.postDownloadEvent(event.newSucceedEvent(enum.DownloadEventRenameTempFileSucceed))
	_ = os.Remove(checkpoint.checkpointPath)
	return &DownloadFileOutput{*headOutput}, nil
}

func verifyDownloadTempFile(path string, size int64, wantCRC uint64) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	checksum := crc64.New(crc64.MakeTable(crc64.ECMA))
	n, err := io.Copy(checksum, file)
	return n == size && checksum.Sum64() == wantCRC, err
}
