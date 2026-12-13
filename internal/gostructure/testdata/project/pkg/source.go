package example

import (
	"context"
	alias "example.org/service"
)

type Worker[T any] struct{}

const Max = 3

var Ready = true

func Run(ctx context.Context) {}
func (w *Worker[T]) Start()   {}
