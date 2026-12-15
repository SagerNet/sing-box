package libbox

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/varbin"
)

func EncodeChunkedMessage(data []byte) []byte {
	var buffer bytes.Buffer
	binary.Write(&buffer, binary.BigEndian, uint16(len(data)))
	buffer.Write(data)
	return buffer.Bytes()
}

func DecodeLengthChunk(data []byte) int32 {
	return int32(binary.BigEndian.Uint16(data))
}

const (
	MessageTypeError = iota
	MessageTypeProfileList
	MessageTypeProfileContentRequest
	MessageTypeProfileContent
)

type ErrorMessage struct {
	Message string
}

func EncodeErrorMessage(message ErrorMessage) []byte {
	var buffer bytes.Buffer
	buffer.WriteByte(MessageTypeError)
	writeString(&buffer, message.Message)
	return buffer.Bytes()
}

func DecodeErrorMessage(data []byte) (ErrorMessage, error) {
	reader := bytes.NewReader(data)
	messageType, err := reader.ReadByte()
	if err != nil {
		return ErrorMessage{}, err
	}
	if messageType != MessageTypeError {
		return ErrorMessage{}, E.New("invalid message")
	}
	var message ErrorMessage
	message.Message, err = readString(reader)
	if err != nil {
		return ErrorMessage{}, err
	}
	return message, nil
}

const (
	ProfileTypeLocal int32 = iota
	ProfileTypeiCloud
	ProfileTypeRemote
)

type ProfilePreview struct {
	ProfileID int64
	Name      string
	Type      int32
}

func EncodeProfiles(profiles []ProfilePreview) []byte {
	var buffer bytes.Buffer
	buffer.WriteByte(MessageTypeProfileList)
	binary.Write(&buffer, binary.BigEndian, uint16(len(profiles)))
	for _, preview := range profiles {
		binary.Write(&buffer, binary.BigEndian, preview.ProfileID)
		writeString(&buffer, preview.Name)
		binary.Write(&buffer, binary.BigEndian, preview.Type)
	}
	return buffer.Bytes()
}

func DecodeProfiles(data []byte) ([]ProfilePreview, error) {
	reader := bytes.NewReader(data)
	messageType, err := reader.ReadByte()
	if err != nil {
		return nil, err
	}
	if messageType != MessageTypeProfileList {
		return nil, E.New("invalid message")
	}
	var profileCount uint16
	err = binary.Read(reader, binary.BigEndian, &profileCount)
	if err != nil {
		return nil, err
	}
	profiles := make([]ProfilePreview, 0, profileCount)
	for i := 0; i < int(profileCount); i++ {
		var profile ProfilePreview
		err = binary.Read(reader, binary.BigEndian, &profile.ProfileID)
		if err != nil {
			return nil, err
		}
		profile.Name, err = readString(reader)
		if err != nil {
			return nil, err
		}
		err = binary.Read(reader, binary.BigEndian, &profile.Type)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

type ProfileContentRequest struct {
	ProfileID int64
}

func EncodeProfileContentRequest(request ProfileContentRequest) []byte {
	var buffer bytes.Buffer
	buffer.WriteByte(MessageTypeProfileContentRequest)
	binary.Write(&buffer, binary.BigEndian, request.ProfileID)
	return buffer.Bytes()
}

func DecodeProfileContentRequest(data []byte) (ProfileContentRequest, error) {
	reader := bytes.NewReader(data)
	messageType, err := reader.ReadByte()
	if err != nil {
		return ProfileContentRequest{}, err
	}
	if messageType != MessageTypeProfileContentRequest {
		return ProfileContentRequest{}, E.New("invalid message")
	}
	var request ProfileContentRequest
	err = binary.Read(reader, binary.BigEndian, &request.ProfileID)
	if err != nil {
		return ProfileContentRequest{}, err
	}
	return request, nil
}

type ProfileContent struct {
	Name               string
	Type               int32
	Config             string
	RemotePath         string
	AutoUpdate         bool
	AutoUpdateInterval int32
	LastUpdated        int64
}

func EncodeProfileContent(content ProfileContent) []byte {
	buffer := new(bytes.Buffer)
	buffer.WriteByte(MessageTypeProfileContent)
	buffer.WriteByte(1)
	gWriter := gzip.NewWriter(buffer)
	writer := bufio.NewWriter(gWriter)
	writeStringBuffered(writer, content.Name)
	binary.Write(writer, binary.BigEndian, content.Type)
	writeStringBuffered(writer, content.Config)
	if content.Type != ProfileTypeLocal {
		writeStringBuffered(writer, content.RemotePath)
	}
	if content.Type == ProfileTypeRemote {
		binary.Write(writer, binary.BigEndian, content.AutoUpdate)
		binary.Write(writer, binary.BigEndian, content.AutoUpdateInterval)
		binary.Write(writer, binary.BigEndian, content.LastUpdated)
	}
	writer.Flush()
	gWriter.Flush()
	gWriter.Close()
	return buffer.Bytes()
}

func DecodeProfileContent(data []byte) (ProfileContent, error) {
	reader := bytes.NewReader(data)
	messageType, err := reader.ReadByte()
	if err != nil {
		return ProfileContent{}, err
	}
	if messageType != MessageTypeProfileContent {
		return ProfileContent{}, E.New("invalid message")
	}
	version, err := reader.ReadByte()
	if err != nil {
		return ProfileContent{}, err
	}
	gReader, err := gzip.NewReader(reader)
	if err != nil {
		return ProfileContent{}, E.Cause(err, "unsupported profile")
	}
	bReader := varbin.StubReader(gReader)
	var content ProfileContent
	content.Name, err = readString(bReader)
	if err != nil {
		return ProfileContent{}, err
	}
	err = binary.Read(bReader, binary.BigEndian, &content.Type)
	if err != nil {
		return ProfileContent{}, err
	}
	content.Config, err = readString(bReader)
	if err != nil {
		return ProfileContent{}, err
	}
	if content.Type != ProfileTypeLocal {
		content.RemotePath, err = readString(bReader)
		if err != nil {
			return ProfileContent{}, err
		}
	}
	if content.Type == ProfileTypeRemote || (version == 0 && content.Type != ProfileTypeLocal) {
		err = binary.Read(bReader, binary.BigEndian, &content.AutoUpdate)
		if err != nil {
			return ProfileContent{}, err
		}
		if version >= 1 {
			err = binary.Read(bReader, binary.BigEndian, &content.AutoUpdateInterval)
			if err != nil {
				return ProfileContent{}, err
			}
		}
		err = binary.Read(bReader, binary.BigEndian, &content.LastUpdated)
		if err != nil {
			return ProfileContent{}, err
		}
	}
	return content, nil
}

func readString(reader io.ByteReader) (string, error) {
	length, err := binary.ReadUvarint(reader)
	if err != nil {
		return "", err
	}
	var result []byte
	for range length {
		var value byte
		value, err = reader.ReadByte()
		if err != nil {
			return "", err
		}
		result = append(result, value)
	}
	return string(result), nil
}

func writeString(buffer *bytes.Buffer, value string) {
	varbin.WriteUvarint(buffer, uint64(len(value)))
	buffer.WriteString(value)
}

func writeStringBuffered(writer *bufio.Writer, value string) {
	varbin.WriteUvarint(writer, uint64(len(value)))
	writer.WriteString(value)
}
