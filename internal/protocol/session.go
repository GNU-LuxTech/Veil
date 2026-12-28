// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 GNU-LuxTech <contact@gnuluxtech.com>

package protocol

import (
	"encoding/json"
	"fmt"
)

// SessionMode identifies whether a hosted onion service is running in 1:1 chat or Group Room mode.
type SessionMode uint8

const (
	Mode1to1 SessionMode = 0x01
	ModeRoom SessionMode = 0x02
)

// SessionHello is sent by the host inside directional AEAD immediately after PerformHandshake
// so dialing peers know whether they connected to a 1:1 host or an Ephemeral Group Room.
type SessionHello struct {
	Version       uint8       `json:"v"`
	Mode          SessionMode `json:"mode"`
	KnockRequired bool        `json:"knock,omitempty"`
	MaxPeers      int         `json:"max_peers,omitempty"`
}

// SessionDecision is sent inside directional AEAD to accept or reject an incoming 1:1 connection
// or to reject a room knock/lobby request cleanly with a human-readable reason.
type SessionDecision struct {
	Accepted bool   `json:"accepted"`
	Reason   string `json:"reason,omitempty"`
}

// SendSessionHello encodes and transmits a padded AEAD SessionHello frame.
func SendSessionHello(sess *SessionConn, hello SessionHello) error {
	if hello.Version == 0 {
		hello.Version = 1
	}
	payload, err := json.Marshal(hello)
	if err != nil {
		return fmt.Errorf("failed to marshal session hello: %w", err)
	}
	return sess.SendFrame(MsgTypeSessionHello, payload)
}

// ReadSessionHello reads the host's AEAD SessionHello frame, ignoring any MsgTypeDummy cover frames.
func ReadSessionHello(sess *SessionConn) (SessionHello, error) {
	for {
		mt, payload, err := sess.ReadFrame()
		if err != nil {
			return SessionHello{}, err
		}
		if mt == MsgTypeDummy {
			continue
		}
		if mt != MsgTypeSessionHello {
			return SessionHello{}, fmt.Errorf("unexpected frame type 0x%02x while waiting for session hello", mt)
		}
		var hello SessionHello
		if err := json.Unmarshal(payload, &hello); err != nil {
			return SessionHello{}, fmt.Errorf("invalid session hello payload: %w", err)
		}
		if hello.Mode != Mode1to1 && hello.Mode != ModeRoom {
			return SessionHello{}, fmt.Errorf("unsupported session mode %d", hello.Mode)
		}
		return hello, nil
	}
}

// SendSessionDecision encodes and transmits a padded AEAD SessionDecision control frame.
func SendSessionDecision(sess *SessionConn, accepted bool, reason string) error {
	payload, err := json.Marshal(SessionDecision{
		Accepted: accepted,
		Reason:   reason,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal session decision: %w", err)
	}
	return sess.SendFrame(MsgTypeSessionControl, payload)
}

// ReadSessionDecision reads a padded AEAD SessionDecision control frame, ignoring MsgTypeDummy cover frames.
func ReadSessionDecision(sess *SessionConn) (SessionDecision, error) {
	for {
		mt, payload, err := sess.ReadFrame()
		if err != nil {
			return SessionDecision{}, err
		}
		if mt == MsgTypeDummy {
			continue
		}
		if mt != MsgTypeSessionControl {
			return SessionDecision{}, fmt.Errorf("unexpected frame type 0x%02x while waiting for session decision", mt)
		}
		var dec SessionDecision
		if err := json.Unmarshal(payload, &dec); err != nil {
			return SessionDecision{}, fmt.Errorf("invalid session decision payload: %w", err)
		}
		return dec, nil
	}
}
