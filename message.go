package main

import (
	"fmt"
	"time"
)

const systemName = "System"

const namePrompt = "[ENTER YOUR NAME]: "

const welcome = "Welcome to TCP-Chat!\n" +
	"         _nnnn_\n" +
	"        dGGGGMMb\n" +
	"       @p~qp~~qMb\n" +
	"       M|@||@) M|\n" +
	"       @,----.JM|\n" +
	"      JS^\\__/  qKL\n" +
	"     dZP        qKRb\n" +
	"    dZP          qKKb\n" +
	"   fZP            SMMb\n" +
	"   HZM            MMMM\n" +
	"   FqM            MMMM\n" +
	" __| \".        |\\dS\"qML\n" +
	" |    `.       | `' \\Zq\n" +
	"_)      \\.___.,|     .'\n" +
	"\\____   )MMMMMP|   .'\n" +
	"     `-'       `--'\n"

// formatMessage builds one chat line: [2020-01-20 15:48:41][name]: text
func formatMessage(when time.Time, name, text string) string {
	return fmt.Sprintf("[%s][%s]: %s\n", when.Format("2006-01-02 15:04:05"), name, text)
}
