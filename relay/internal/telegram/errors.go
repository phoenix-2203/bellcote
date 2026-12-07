package telegram

import "errors"

func errorsAs(err error, target **RetryError) bool { return errors.As(err, target) }
