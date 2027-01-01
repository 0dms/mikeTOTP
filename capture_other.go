//go:build !darwin && !linux && !windows

package main

import (
	"context"
	"image"
)

func captureScreens(context.Context) ([]*image.Gray, error) { return nil, errScreenAccess }
