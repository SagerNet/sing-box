package libbox

import (
	"context"
	"io"
	"slices"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
)

const taildropReadBlockSize = 256 * 1024

func (c *CommandClient) SendTaildropFiles(ctx context.Context, options TaildropSendOptions, handler TaildropSendHandler) error {
	if len(options.Files) == 0 {
		return E.New("no files to send")
	}
	files := make([]*daemon.TaildropOutgoingFile, len(options.Files))
	for index, file := range options.Files {
		if file.Size < TaildropUnknownSize {
			return E.New("invalid file size")
		}
		files[index] = &daemon.TaildropOutgoingFile{Name: file.Name, Size: file.Size}
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return E.Cause(err, "send taildrop files")
	}
	if c.standalone {
		defer c.closeConnection()
	}
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(parentCtx, cancel)
	defer stop()
	stream, err := client.SendTaildropFiles(streamCtx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return E.Cause(err, "send taildrop files")
	}

	uploadDone := make(chan error, 1)
	go func() {
		uploadErr := uploadTaildropFiles(streamCtx, stream, &daemon.TaildropSendStart{
			EndpointTag:  options.EndpointTag,
			PeerStableID: options.PeerStableID,
			Files:        files,
		}, handler)
		if uploadErr != nil {
			cancel()
		}
		uploadDone <- uploadErr
	}()
	for {
		message, recvErr := stream.Recv()
		if recvErr != nil {
			cancel()
			uploadErr := <-uploadDone
			if uploadErr != nil {
				return uploadErr
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if recvErr == io.EOF {
				return nil
			}
			return E.Cause(recvErr, "taildrop send")
		}
		progress := message.GetProgress()
		if progress == nil {
			continue
		}
		if progress.FileCompleted {
			handler.OnFileCompleted(progress.FileIndex, progress.SentBytes)
		} else {
			handler.OnProgress(progress.FileIndex, progress.SentBytes)
		}
	}
}

func uploadTaildropFiles(ctx context.Context, stream daemon.StartedService_SendTaildropFilesClient, start *daemon.TaildropSendStart, handler TaildropSendHandler) error {
	// grpc-go reports the remote status through Recv even when Send only reports EOF.
	err := stream.Send(&daemon.TaildropSendClientMessage{
		Message: &daemon.TaildropSendClientMessage_Start{Start: start},
	})
	if err != nil {
		return nil
	}
	for index := range start.Files {
		for {
			data, readErr := handler.ReadChunk(ctx, int32(index), taildropReadBlockSize)
			if ctx.Err() != nil {
				return nil
			}
			if readErr != nil {
				return readErr
			}
			if len(data) == 0 {
				break
			}
			for chunk := range slices.Chunk(data, daemon.TaildropChunkSize) {
				err = stream.Send(&daemon.TaildropSendClientMessage{
					Message: &daemon.TaildropSendClientMessage_Chunk{Chunk: &daemon.TaildropFileChunk{Data: chunk}},
				})
				if err != nil {
					return nil
				}
			}
		}
		err = stream.Send(&daemon.TaildropSendClientMessage{
			Message: &daemon.TaildropSendClientMessage_FileDone{FileDone: &daemon.TaildropFileDone{}},
		})
		if err != nil {
			return nil
		}
	}
	return nil
}
