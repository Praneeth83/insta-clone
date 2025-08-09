package models

import (
	"time"
)

type Like struct {
	ID        uint `gorm:"primaryKey"`
	UserID    uint `gorm:"index;not null"`
	ItemID    uint `gorm:"index;not null"`
	CreatedAt time.Time
	User      User `gorm:"constraint:OnDelete:CASCADE"`
	Item      Item `gorm:"constraint:OnDelete:CASCADE"`
}

func (Like) TableName() string {
	return "likes"
}
