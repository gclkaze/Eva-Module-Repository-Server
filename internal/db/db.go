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
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gclkaze/eva-telemetry/redact"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/logger"
	"github.com/gclkaze/evamodulerepositoryserver/pkg/runtime"
	"github.com/magiconair/properties"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

type EvaModuleRepositoryDatabase struct {
	logger logger.ILogger
	c      *EvaModuleRepositoryDatabaseConfig
	db     *gorm.DB

	moduleRepo          repositories.ModuleRepository
	releaseRepo         repositories.ReleaseRepository
	releaseStatusRepo   repositories.ReleaseStatusRepository
	developerRepo       repositories.DeveloperRepository
	userAccountRepo     repositories.UserAccountRepository
	moduleOwnerRepo     repositories.ModuleOwnerRepository
	devModuleOwnerRepo  repositories.DeveloperModuleOwnerRepository
	moduleOwnerTypeRepo repositories.ModuleOwnerTypesRepository
	keywordRepo         repositories.KeywordRepository
	userPermissionRepo  repositories.UserPermissionRepository
	userRoleRepo        repositories.UserRoleRepository
	devAccountRepo      repositories.DeveloperRepository
	releaseStatRepo     repositories.ReleaseStatisticsRepository
}

func NewEvaModuleRepositoryDatabase() *EvaModuleRepositoryDatabase {
	inst := &EvaModuleRepositoryDatabase{}
	return inst
}

func (db EvaModuleRepositoryDatabase) getConfig(p *properties.Properties) *gorm.Config {
	// gorm's default logger writes to os.Stdout itself and quotes values, so it
	// is built here both ways, through redact.All (BL-326)
	cfg := glogger.Config{SlowThreshold: 200 * time.Millisecond, LogLevel: glogger.Warn, Colorful: true}
	if p.GetBool("sql_debug", false) {
		cfg.SlowThreshold = time.Second // Log queries slower than this
		cfg.LogLevel = glogger.Info     // Log level: Silent, Error, Warn, Info
	}
	return &gorm.Config{
		Logger: glogger.New(log.New(redact.Writer{W: os.Stdout}, "\r\n", log.LstdFlags), cfg),
	}

}

func (db *EvaModuleRepositoryDatabase) Initialize(p *properties.Properties) error {
	db.logger = runtime.CreateLogger(p)

	if p == nil {
		return fmt.Errorf("couln't read application properties")
	}

	db.c = NewEvaModuleRepositoryDatabaseConfig()
	error := db.c.LoadFromProperties(p)
	if error != nil {
		return error
	}
	connectionString := db.c.GetConnectionString()

	db.db, error = gorm.Open(mysql.Open(connectionString), db.getConfig(p))
	if error != nil {
		return fmt.Errorf("failed to connect to database: %s ", error.Error())
	}

	// Bring the schema up to date; a server whose schema is behind must not start
	err := db.db.AutoMigrate(
		&models.ModuleReleaseStatus{},
		&models.ModuleOwnerType{},
		&models.ModuleOwner{},
		&models.UserPermission{},
		&models.UserRole{},
		&models.UserAccount{},
		&models.Developer{},
		&models.Module{},
		&models.ModuleRelease{},
		&models.DeveloperModuleOwner{},
		&models.Keyword{},
		&models.ReleaseStatistics{},
		&models.ReleaseLayoutMove{},
		&models.InstanceCredential{},
	)
	if err != nil {
		return fmt.Errorf("the database schema is not up to date and could not be migrated: %s", err.Error())
	}

	// module names are unique per owner (idx_module_owner_repr, made by AutoMigrate); AutoMigrate does not drop the old database-wide index
	if db.db.Migrator().HasIndex(&models.Module{}, "idx_module_repr") {
		if err := db.db.Migrator().DropIndex(&models.Module{}, "idx_module_repr"); err != nil {
			return fmt.Errorf("could not drop the old module name index idx_module_repr: %s", err.Error())
		}
	}

	// an owner is unique by type, entity and organization (idx_type_entity_org); the old index has no organization, so two organizations would collide
	if db.db.Migrator().HasIndex(&models.ModuleOwner{}, "idx_type_entity") {
		if err := db.db.Migrator().DropIndex(&models.ModuleOwner{}, "idx_type_entity"); err != nil {
			return fmt.Errorf("could not drop the old module owner index idx_type_entity: %s", err.Error())
		}
	}

	db.initializeRepositories()
	error = db.initializeData()
	return error
}

// Ping reports whether the database is reachable
func (db *EvaModuleRepositoryDatabase) Ping(ctx context.Context) error {
	sqlDB, err := db.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func (db *EvaModuleRepositoryDatabase) CleanDB() {
	dbName := db.c.GetDBName()
	if !strings.Contains(dbName, "_test") {
		db.logger.Printf("db", "Dropping tables of db %s", dbName)
		return
	}
	err := db.db.Migrator().DropTable(
		&models.ModuleReleaseStatus{},
		&models.ModuleOwnerType{},
		&models.ModuleOwner{},
		&models.UserPermission{},
		&models.UserRole{},
		&models.UserAccount{},
		&models.Developer{},
		&models.Module{},
		&models.ModuleRelease{},
		&models.DeveloperModuleOwner{},
		&models.Keyword{},
		&models.ReleaseStatistics{},
		&models.ReleaseLayoutMove{},
		&models.InstanceCredential{},
	)
	if err != nil {
		log.Fatal(err)
	}

	err = db.db.Migrator().DropTable(
		"user_roles",
		"release_keywords",
		"user_role_permissions",
		"module_keywords",
	)
	if err != nil {
		log.Fatal(err)
	}

}

func (db *EvaModuleRepositoryDatabase) initializeData() error {
	err := db.releaseStatusRepo.Initialize()
	if err != nil {
		return err
	}
	err = db.moduleOwnerTypeRepo.Initialize()
	return err
}

func (db *EvaModuleRepositoryDatabase) initializeRepositories() error {
	db.releaseRepo = repositories.NewReleaseRepository(db.db)
	db.releaseStatusRepo = repositories.NewReleaseStatusRepository(db.db)
	db.moduleRepo = repositories.NewModuleRepository(db.db, db.releaseStatusRepo)

	db.developerRepo = repositories.NewDeveloperRepository(db.db)
	db.userAccountRepo = repositories.NewUserAccountRepository(db.db)
	db.devAccountRepo = repositories.NewDeveloperRepository(db.db)
	db.moduleOwnerRepo = repositories.NewModuleOwnerRepository(db.db)
	db.devModuleOwnerRepo = repositories.NewDeveloperModuleOwnerRepository(db.db)
	db.moduleOwnerTypeRepo = repositories.NewModuleOwnerTypesRepository(db.db)
	db.keywordRepo = repositories.NewKeywordRepository(db.db)
	db.userPermissionRepo = repositories.NewUserPermissionRepository(db.db)
	db.userRoleRepo = repositories.NewUserRoleRepository(db.db)
	db.releaseStatRepo = repositories.NewReleaseStatisticsRepository(db.db)
	return nil
}

func (db EvaModuleRepositoryDatabase) GetInstanceCredentialRepository() repositories.InstanceCredentialRepository {
	return repositories.NewInstanceCredentialRepository(db.db)
}

func (db EvaModuleRepositoryDatabase) GetReleaseStatisticsRepository() repositories.ReleaseStatisticsRepository {
	return db.releaseStatRepo
}

func (db EvaModuleRepositoryDatabase) GetModuleRepository() repositories.ModuleRepository {
	return db.moduleRepo
}

func (db EvaModuleRepositoryDatabase) GetReleaseRepository() repositories.ReleaseRepository {
	return db.releaseRepo
}

func (db EvaModuleRepositoryDatabase) GetReleaseStatusRepository() repositories.ReleaseStatusRepository {
	return db.releaseStatusRepo
}

func (db EvaModuleRepositoryDatabase) GetDeveloperRepository() repositories.DeveloperRepository {
	return db.developerRepo
}

func (db EvaModuleRepositoryDatabase) GetUserAccountRepository() repositories.UserAccountRepository {
	return db.userAccountRepo
}

func (db EvaModuleRepositoryDatabase) GetDevAccountRepository() repositories.DeveloperRepository {
	return db.devAccountRepo
}

func (db EvaModuleRepositoryDatabase) GetModuleOwnerRepository() repositories.ModuleOwnerRepository {
	return db.moduleOwnerRepo
}

func (db EvaModuleRepositoryDatabase) GetDeveloperModuleOwnerRepository() repositories.DeveloperModuleOwnerRepository {
	return db.devModuleOwnerRepo
}

func (db EvaModuleRepositoryDatabase) GetModuleOwnerTypeRepository() repositories.ModuleOwnerTypesRepository {
	return db.moduleOwnerTypeRepo
}

func (db EvaModuleRepositoryDatabase) GetKeywordRepository() repositories.KeywordRepository {
	return db.keywordRepo
}

func (db EvaModuleRepositoryDatabase) GetUserPermissionRepository() repositories.UserPermissionRepository {
	return db.userPermissionRepo
}

func (db EvaModuleRepositoryDatabase) GetUserRoleRepository() repositories.UserRoleRepository {
	return db.userRoleRepo
}
