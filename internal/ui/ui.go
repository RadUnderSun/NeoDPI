package ui

import (
	"fmt"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/fatih/color"
)

var (
	yellow = color.New(color.FgYellow).SprintFunc()
	red    = color.New(color.FgRed).SprintFunc()
	green  = color.New(color.FgGreen).SprintFunc()
	cyan   = color.New(color.FgCyan).SprintFunc()
)

func Pause() {
	prompt := &survey.Password{Message: "Press Enter to continue..."}
	survey.AskOne(prompt, nil)
}

func Warn(message string) {
	fmt.Println(yellow(message))
}

func Error(message string) {
	fmt.Println(red(message))
}

func Success(message string) {
	fmt.Println(green(message))
}

func Truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit-3] + "..."
}

func ClearScreen() {
	fmt.Print("\033[H\033[2J")
}

func PrintColored(format string, args ...interface{}) {
	fmt.Printf(format, args...)
}

func GreenText(s string) string  { return green(s) }
func RedText(s string) string    { return red(s) }
func YellowText(s string) string { return yellow(s) }
func CyanText(s string) string   { return cyan(s) }

func BoldGreen(s string) string {
	return color.New(color.FgGreen, color.Bold).Sprint(s)
}

func BoldYellow(s string) string {
	return color.New(color.FgYellow, color.Bold).Sprint(s)
}

func BoldRed(s string) string {
	return color.New(color.FgRed, color.Bold).Sprint(s)
}

func Dim(s string) string {
	return color.New(color.Faint).Sprint(s)
}

func Magenta(s string) string {
	return color.New(color.FgMagenta).Sprint(s)
}

func Separator() string {
	return strings.Repeat("─", 50)
}