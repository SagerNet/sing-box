package libbox

import (
	"context"

	"github.com/sagernet/sing-box/daemon"
)

const TaildropUnknownSize = daemon.TaildropUnknownSize

type TaildropInbox struct {
	EndpointTag string
	Files       []TaildropFile
	Receiving   []TaildropReceivingFile
}

type TaildropFile struct {
	Name       string
	Size       int64
	SenderName string
	ModifiedAt int64
}

type TaildropReceivingFile struct {
	Name          string
	Size          int64
	ReceivedBytes int64
	SenderID      string
	SenderName    string
}

type TaildropInboxHandler interface {
	OnInboxUpdate(inbox TaildropInbox)
	OnError(message string)
}

type TaildropInboxSubscription struct {
	streamSession
}

func taildropInboxFromGRPC(inbox *daemon.TaildropInbox) TaildropInbox {
	result := TaildropInbox{
		EndpointTag: inbox.EndpointTag,
		Files:       make([]TaildropFile, 0, len(inbox.Files)),
		Receiving:   make([]TaildropReceivingFile, 0, len(inbox.Receiving)),
	}
	for _, file := range inbox.Files {
		result.Files = append(result.Files, TaildropFile{
			Name:       file.Name,
			Size:       file.Size,
			SenderName: file.SenderName,
			ModifiedAt: file.ModifiedAt,
		})
	}
	for _, file := range inbox.Receiving {
		result.Receiving = append(result.Receiving, TaildropReceivingFile{
			Name:          file.Name,
			Size:          file.Size,
			ReceivedBytes: file.ReceivedBytes,
			SenderID:      file.SenderID,
			SenderName:    file.SenderName,
		})
	}
	return result
}

type TaildropOutgoingFile struct {
	Name string
	Size int64
}

type TaildropSendOptions struct {
	EndpointTag  string
	PeerStableID string
	Files        []TaildropOutgoingFile
}

type TaildropDownloadHandler interface {
	OnProgress(downloaded int64, total int64)
	OnFinish(errorMessage string)
}

type TaildropDownloadSession struct {
	streamSession
}

type TaildropSendHandler interface {
	ReadChunk(ctx context.Context, fileIndex int32, maxBytes int32) ([]byte, error)
	OnProgress(fileIndex int32, sentBytes int64)
	OnFileCompleted(fileIndex int32, sentBytes int64)
}
