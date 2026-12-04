package service

import "fmt"

type segmentNotFoundError struct {
	segmentID string
}

func (err segmentNotFoundError) Error() string {
	return fmt.Sprintf("segment not found: %s", err.segmentID)
}

func ErrSegmentNotFound(segmentID string) error {
	return segmentNotFoundError{segmentID: segmentID}
}

type unknownSpeakerError struct {
	speakerID string
}

func (err unknownSpeakerError) Error() string {
	return fmt.Sprintf("unknown speaker: %s", err.speakerID)
}

func ErrUnknownSpeaker(speakerID string) error {
	return unknownSpeakerError{speakerID: speakerID}
}

type wordIndexError struct {
	segmentID string
	wordIndex int
}

func (err wordIndexError) Error() string {
	return fmt.Sprintf("word index %d out of range for segment %s", err.wordIndex, err.segmentID)
}

func ErrWordIndexOutOfRange(segmentID string, wordIndex int) error {
	return wordIndexError{segmentID: segmentID, wordIndex: wordIndex}
}
