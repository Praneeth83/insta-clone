package handlers

import (
	"errors"
	"like-backend/models"

	"gorm.io/gorm"
)

type ItemResponse struct {
	ID        uint `json:"id"`
	LikeCount int  `json:"like_count"`
	Liked     bool `json:"liked"`
}

func GetOrCreateUser(db *gorm.DB, username string) (*models.User, error) {
	var user models.User
	err := db.Where("username = ?", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		user = models.User{Username: username}
		if err := db.Create(&user).Error; err != nil {
			return nil, err
		}
		return &user, nil
	} else if err != nil {
		return nil, err
	}
	return &user, nil
}

func GetAllItemsWithLikes(db *gorm.DB, userID uint) ([]ItemResponse, error) {
	var items []models.Item
	if err := db.Find(&items).Error; err != nil {
		return nil, err
	}

	var likedLikes []models.Like
	if err := db.Where("user_id = ?", userID).Find(&likedLikes).Error; err != nil {
		return nil, err
	}

	likedItemIDs := make(map[uint]bool)
	for _, l := range likedLikes {
		likedItemIDs[l.ItemID] = true
	}

	type LikeCount struct {
		ItemID uint
		Count  int
	}

	var likeCounts []LikeCount
	db.Model(&models.Like{}).
		Select("item_id, COUNT(*) as count").
		Group("item_id").
		Scan(&likeCounts)

	countMap := make(map[uint]int)
	for _, c := range likeCounts {
		countMap[c.ItemID] = c.Count
	}

	// Compose response
	response := make([]ItemResponse, len(items))
	for i, item := range items {
		response[i] = ItemResponse{
			ID:        item.ID,
			LikeCount: countMap[item.ID],
			Liked:     likedItemIDs[item.ID],
		}
	}

	return response, nil
}

func ToggleLike(db *gorm.DB, username string, itemID uint) (bool, int, error) {
	user, err := GetOrCreateUser(db, username)
	if err != nil {
		return false, 0, err
	}

	var existingLike models.Like
	err = db.Where("user_id = ? AND item_id = ?", user.ID, itemID).First(&existingLike).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		newLike := models.Like{UserID: user.ID, ItemID: itemID}
		if err := db.Create(&newLike).Error; err != nil {
			return false, 0, err
		}
	} else if err == nil {
		// Remove like
		if err := db.Delete(&existingLike).Error; err != nil {
			return false, 0, err
		}
	} else {
		return false, 0, err
	}

	// Get new like count
	var count int64
	db.Model(&models.Like{}).Where("item_id = ?", itemID).Count(&count)

	// Return liked status and count
	return err == gorm.ErrRecordNotFound, int(count), nil
}

func GetLikeCounts(db *gorm.DB) (map[uint]int, error) {
	type LikeCount struct {
		ItemID uint
		Count  int
	}
	var likeCounts []LikeCount
	err := db.Model(&models.Like{}).
		Select("item_id, COUNT(*) as count").
		Group("item_id").
		Scan(&likeCounts).Error
	if err != nil {
		return nil, err
	}

	result := make(map[uint]int)
	for _, lc := range likeCounts {
		result[lc.ItemID] = lc.Count
	}
	return result, nil
}

type LikeInfo struct {
	Count     int      `json:"count"`
	Usernames []string `json:"usernames"`
}

func GetLikeInfo(db *gorm.DB) (map[uint]LikeInfo, error) {
	var items []models.Item
	err := db.Preload("Likes.User").Find(&items).Error
	if err != nil {
		return nil, err
	}

	result := make(map[uint]LikeInfo)
	for _, item := range items {
		usernames := make([]string, 0, len(item.Likes))
		for _, like := range item.Likes {
			usernames = append(usernames, like.User.Username)
		}
		result[item.ID] = LikeInfo{
			Count:     len(item.Likes),
			Usernames: usernames,
		}
	}
	return result, nil
}
