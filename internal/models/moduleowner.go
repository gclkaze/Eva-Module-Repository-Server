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

// Package models contains models for the module related classes
package models

import "gorm.io/gorm"

type ModuleOwner struct {
	//	gorm.Model
	//	TypeID   uint            `json:"type_id"`
	//	Type     ModuleOwnerType `gorm:"foreignKey:TypeID"`
	//	EntityID uint            `json:"entity_id"`

	gorm.Model
	TypeID   uint `gorm:"uniqueIndex:idx_type_entity_org"`
	EntityID uint `gorm:"uniqueIndex:idx_type_entity_org"`
	// OrgRef is the platform organization id (a UUID) of an Organization owner; "" for the other owner types
	OrgRef string `gorm:"size:36;uniqueIndex:idx_type_entity_org"`

	Type ModuleOwnerType `gorm:"foreignKey:TypeID"`
}

// IsOrganization tells whether the owner is an organization (its Type must be loaded)
func (o ModuleOwner) IsOrganization() bool {
	return o.Type.Label == Organization.String()
}

// NewOrgModuleOwner is the owner row of an organization: no entity id, the organization id in OrgRef
func NewOrgModuleOwner(t ModuleOwnerType, orgRef string) *ModuleOwner {
	return &ModuleOwner{TypeID: t.ID, Type: t, OrgRef: orgRef}
}

func NewModuleOwner(t ModuleOwnerType, id uint) *ModuleOwner {
	return &ModuleOwner{TypeID: t.ID, Type: t, EntityID: id}
}
