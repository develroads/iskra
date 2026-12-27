package ui

import "github.com/develroads/iskra/draw"

// For the tests from outside.
func ThemeOn(bg uint32) *Theme     { return themeOn(bg) }
func Contrast(a, b uint32) float64 { return contrast(a, b) }
func Luminance(c uint32) float64   { return luminance(c) }
func Grounds() []uint32            { return grounds }

// Spark is the hottest colour of l.
func (k Look) Spark() draw.Style { return k.spark() }
