package models

import (
	"time"
)

type Item struct {
	ID        uint `gorm:"primaryKey"`
	CreatedAt time.Time
	Likes     []Like
}
