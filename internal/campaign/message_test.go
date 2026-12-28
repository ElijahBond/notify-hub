package campaign

import (
	"errors"
	"testing"
)

func TestNewMessage(t *testing.T) {
	const formatted = "  Привет!\nВторая строка  "
	tests := []struct {
		name    string
		input   Message
		want    Message
		wantErr error
	}{
		{
			name:  "preserve text formatting and clear blank fields",
			input: Message{messageType: TextType, text: formatted, fileID: " ", caption: "\t"},
			want:  Message{messageType: TextType, text: formatted},
		},
		{
			name:  "trim video note file ID",
			input: Message{messageType: VideoNoteType, text: " ", fileID: " abc\t", caption: "\n"},
			want:  Message{messageType: VideoNoteType, fileID: "abc"},
		},
		{name: "empty text", input: Message{messageType: TextType}, wantErr: ErrTextRequired},
		{name: "blank text", input: Message{messageType: TextType, text: " \n\t"}, wantErr: ErrTextRequired},
		{name: "text with file", input: Message{messageType: TextType, text: "hello", fileID: "abc"}, wantErr: ErrFileIDForbidden},
		{name: "text with caption", input: Message{messageType: TextType, text: "hello", caption: "caption"}, wantErr: ErrCaptionForbidden},
		{name: "video note without file", input: Message{messageType: VideoNoteType, fileID: " "}, wantErr: ErrFileIDRequired},
		{name: "video note with text", input: Message{messageType: VideoNoteType, fileID: "abc", text: "hello"}, wantErr: ErrTextForbidden},
		{name: "video note with caption", input: Message{messageType: VideoNoteType, fileID: "abc", caption: "caption"}, wantErr: ErrCaptionForbidden},
		{name: "unknown type", input: Message{messageType: "unknown", text: "hello"}, wantErr: ErrUnknownType},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkMessage(t, tt.input, tt.want, tt.wantErr)
		})
	}

	for _, kind := range []MessageType{PhotoType, VideoType, VoiceType, AudioType, DocumentType, AnimationType} {
		t.Run(string(kind), func(t *testing.T) {
			t.Run("with caption", func(t *testing.T) {
				checkMessage(t, Message{messageType: kind, fileID: " abc ", caption: formatted},
					Message{messageType: kind, fileID: "abc", caption: formatted}, nil)
			})
			t.Run("without caption", func(t *testing.T) {
				checkMessage(t, Message{messageType: kind, fileID: "abc", caption: "\t"},
					Message{messageType: kind, fileID: "abc"}, nil)
			})
			t.Run("missing file", func(t *testing.T) {
				checkMessage(t, Message{messageType: kind, fileID: " "}, Message{}, ErrFileIDRequired)
			})
			t.Run("forbidden text", func(t *testing.T) {
				checkMessage(t, Message{messageType: kind, fileID: "abc", text: "hello"}, Message{}, ErrTextForbidden)
			})
		})
	}
}

func checkMessage(t *testing.T, input, want Message, wantErr error) {
	t.Helper()
	got, err := NewMessage(input.messageType, input.text, input.fileID, input.caption)
	if !errors.Is(err, wantErr) {
		t.Errorf("NewMessage() error = %v, want %v", err, wantErr)
	}
	if got != want {
		t.Errorf("NewMessage() = %+v, want %+v", got, want)
	}
}
