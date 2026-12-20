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

package db

import (
	"fmt"
	"os"
	"strconv"

	"github.com/magiconair/properties"
)

type EvaModuleRepositoryDatabaseConfig struct {
	username         string
	pwd              string
	host             string
	port             int
	dbName           string
	connectionString string
}

func NewEvaModuleRepositoryDatabaseConfig() *EvaModuleRepositoryDatabaseConfig {
	inst := &EvaModuleRepositoryDatabaseConfig{}
	return inst
}

// envOr returns the environment variable, or fallback when it is not set.
func envOr(key string, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// LoadFromProperties reads the database settings. MODREPO_DB_HOST, MODREPO_DB_PORT, MODREPO_DB_NAME,
// MODREPO_DB_USER and MODREPO_DB_PASSWORD (named as the other EVA services' ORG_DB_*) take the place of
// the properties db_hostname, db_port, db_name, db_username and db_password when they are set.
func (c *EvaModuleRepositoryDatabaseConfig) LoadFromProperties(p *properties.Properties) error {
	c.port = p.GetInt("db_port", 0)
	if v := os.Getenv("MODREPO_DB_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("MODREPO_DB_PORT is not a number")
		}
		c.port = port
	}
	c.host = envOr("MODREPO_DB_HOST", p.GetString("db_hostname", ""))
	c.dbName = envOr("MODREPO_DB_NAME", p.GetString("db_name", ""))
	if c.host == "" {
		return fmt.Errorf("db host wasn't set (MODREPO_DB_HOST)")
	}
	if c.dbName == "" {
		return fmt.Errorf("db name wasn't set (MODREPO_DB_NAME)")
	}

	username := ""
	pwd := ""
	readFromEnv := p.GetBool("db_read_creds_from_env", false)

	if os.Getenv("MODREPO_DB_USER") != "" || os.Getenv("MODREPO_DB_PASSWORD") != "" {
		username = os.Getenv("MODREPO_DB_USER")
		pwd = os.Getenv("MODREPO_DB_PASSWORD")
	} else if readFromEnv {
		usernameEnvVariableKey := p.GetString("db_username_env", "")
		pwdEnvVariableKey := p.GetString("db_password_env", "")

		if usernameEnvVariableKey == "" {
			return fmt.Errorf("db username environment variable wasn't set")
		}

		if pwdEnvVariableKey == "" {
			return fmt.Errorf("db password environment variable wasn't set")
		}

		username = os.Getenv(usernameEnvVariableKey)
		pwd = os.Getenv(pwdEnvVariableKey)
	} else {
		username = p.GetString("db_username", "")
		pwd = p.GetString("db_password", "")
	}

	if username == "" {
		return fmt.Errorf("db username wasn't set")
	}
	if pwd == "" {
		return fmt.Errorf("db password wasn't set")
	}

	c.username = username
	c.pwd = pwd
	c.connectionString = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local", c.username, c.pwd, c.host, c.port, c.dbName)
	return nil
}

func (c *EvaModuleRepositoryDatabaseConfig) GetConnectionString() string {
	return c.connectionString
}

func (c EvaModuleRepositoryDatabaseConfig) GetDBName() string {
	return c.dbName
}
