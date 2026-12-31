// Copyright (c) 2025 Michail Dorgiakis - gclkaze@gmail.com - https://github.com/gclkaze
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package main

import (
	"fmt"
	"log"
	"os"

	"github.com/gclkaze/eva-telemetry/redact"
	"github.com/gclkaze/evamodulerepositoryserver/cmd/server"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

var TheServer *server.EvaModuleRepositoryServer

// redactLogs passes every log line (the log package, logrus, gin's access line
// and recovery) through redact.All: email addresses and secrets are replaced
// (BL-326). It runs before the server is built: gin keeps the writer it finds.
func redactLogs() {
	log.SetOutput(redact.Writer{W: os.Stderr})
	logrus.SetOutput(redact.Writer{W: os.Stderr})
	gin.DefaultWriter = redact.Writer{W: os.Stdout}
	gin.DefaultErrorWriter = redact.Writer{W: os.Stderr}
}

func main() {
	redactLogs()
	// one-off commands a person runs (Q8-13); without an argument the server starts
	if len(os.Args) > 1 {
		if err := server.RunCommand(os.Args[1:], os.Stdout); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		return
	}
	TheServer = server.NewEvaModuleRepositoryServer()
	error := TheServer.Initialize()
	if error != nil {
		fmt.Println(error)
		os.Exit(1)
	} else {
		if err := TheServer.Run(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.Exit(0)
	}
}
