package view

import "errors"

// as é um atalho para errors.As, usado pelos helpers deste pacote.
func as(err error, target any) bool { return errors.As(err, target) }
