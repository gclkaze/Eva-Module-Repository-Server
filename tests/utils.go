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

// Package tests contains the tests!
package tests

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gclkaze/evamodulerepositoryserver/cmd/server"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/magiconair/properties"
)

var TheTestServer *server.EvaModuleRepositoryServer
var OldUploadLimit int64

// testPropertiesPath and testTempDir are set by StartServer: the committed properties file
// plus the database and folder settings of this run, written to a temp dir.
var testPropertiesPath string
var testTempDir string

// writeTestProperties copies tests/application_test.properties into a temp dir and fills in
// the database (MODREPO_DB_HOST, MODREPO_DB_PORT, MODREPO_DB_NAME) and the module and release
// folders. The user and password are read by the server itself from MODREPO_DB_USER and
// MODREPO_DB_PASSWORD (db_username_env, db_password_env in the committed file).
// The database name must contain _test, because CleanDB drops tables.
func writeTestProperties() (string, error) {
	currentPath, _ := os.Getwd()
	props, err := properties.LoadFile(path.Join(currentPath, "application_test.properties"), properties.UTF8)
	if err != nil {
		return "", err
	}
	for _, name := range []string{"MODREPO_DB_HOST", "MODREPO_DB_PORT", "MODREPO_DB_NAME", "MODREPO_DB_USER", "MODREPO_DB_PASSWORD"} {
		if os.Getenv(name) == "" {
			return "", fmt.Errorf("%s is not set: the tests need a throwaway test database", name)
		}
	}
	if !strings.Contains(os.Getenv("MODREPO_DB_NAME"), "_test") {
		return "", fmt.Errorf("MODREPO_DB_NAME must contain _test")
	}
	dir, err := os.MkdirTemp("", "modrepo-tests-")
	if err != nil {
		return "", err
	}
	// forward slashes: the properties format treats a backslash as an escape
	testTempDir = filepath.ToSlash(dir)
	overrides := map[string]string{
		"db_hostname":    os.Getenv("MODREPO_DB_HOST"),
		"db_port":        os.Getenv("MODREPO_DB_PORT"),
		"db_name":        os.Getenv("MODREPO_DB_NAME"),
		"module_folder":  path.Join(testTempDir, "modules"),
		"release_folder": path.Join(testTempDir, "releases"),
	}
	for k, v := range overrides {
		if _, _, err = props.Set(k, v); err != nil {
			return "", err
		}
	}
	p := path.Join(testTempDir, "application_test.properties")
	if err = os.WriteFile(p, []byte(props.String()), 0o600); err != nil {
		return "", err
	}
	return p, nil
}

func StartServer() *gin.Engine {
	utils.PasswordQualityCheckDisabled = true
	os.Setenv(services.JWTSecretEnv, "throwaway-test-secret-0123456789-abcdef")

	TheTestServer = server.NewEvaModuleRepositoryServer()
	p, error := writeTestProperties()
	if error != nil {
		fmt.Println(error)
		os.Exit(1)
	}
	testPropertiesPath = p
	error = TheTestServer.InitializeWithPropertiesPath(p)
	//TheTestServer.ClearModuleFolders()
	if error != nil {
		fmt.Println(error)
		os.Exit(1)
	} else {
		return TheTestServer.GetRouter()

	}
	return nil
}

func ResetUploadLimit(limit int64) int64 {
	old, error := TheTestServer.ResetRouterWithUploadLimit(testPropertiesPath, limit)

	if error != nil {
		fmt.Println(error)
		os.Exit(1)
	}

	return old
}

func ClearModuleFolders() {
	TheTestServer.ClearModuleFolders()
}

func TeardownServer() {
	utils.PasswordQualityCheckDisabled = false
	if TheTestServer == nil {
		fmt.Print("test Server hasn't been initialized")
		os.Exit(1)
	}

	TheTestServer.CleanDB()
	TheTestServer.ClearModuleFolders()
	os.RemoveAll(testTempDir)
}

func GetDefaultUserPassword() string {
	return TheTestServer.GetBackend().GetProperties().GetString("default_password", "")
}
