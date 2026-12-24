package errs

import (
	"errors"
	"fmt"
)

type Code int

const (
	OK            Code = 0
	Unknown       Code = 10000
	InvalidParams Code = 10001
	Unauthorized  Code = 10002
	NotFound      Code = 10003
	Internal      Code = 10004
)

var messages = map[Code]string{
	OK:            "成功",
	Unknown:       "未知错误",
	InvalidParams: "参数错误",
	Unauthorized:  "未授权",
	NotFound:      "资源不存在",
	Internal:      "内部错误",
}

func (c Code) Message() string {
	if msg, ok := messages[c]; ok {
		return msg
	}
	return messages[Unknown]
}

type Error struct {
	Code Code
	Msg  string
	Err  error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("code=%d msg=%s err=%v", e.Code, e.Msg, e.Err)
	}
	return fmt.Sprintf("code=%d msg=%s", e.Code, e.Msg)
}

func (e *Error) Unwrap() error {
	return e.Err
}

func New(code Code, msg string) error {
	if msg == "" {
		msg = code.Message()
	}
	return &Error{Code: code, Msg: msg}
}

func Wrap(code Code, msg string, err error) error {
	if msg == "" {
		msg = code.Message()
	}
	return &Error{Code: code, Msg: msg, Err: err}
}

func Is(err error, code Code) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Code == code
	}
	return false
}

func CodeOf(err error) Code {
	if err == nil {
		return OK
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return Unknown
}
