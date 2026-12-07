package data

import (
	"fmt"
	"slices"
	"zzz_helper/modules/zzz/models"
)

type SEngineInfo []models.WeaponEngineInfo

func (entries SEngineInfo) Find(name string) *models.WeaponEngineInfo {
	for i := range entries {
		if entries[i].Name == name || slices.Contains(entries[i].Aliases, name) {
			return &entries[i]
		}
	}
	return nil
}

func (this SEngineInfo) GetInfo(name string, star int) (info models.WeaponEngine, err error) {
	if entry := this.Find(name); entry != nil {
		for _, weaponStar := range entry.Stars {
			if weaponStar.Level == star {
				return weaponStar, nil
			}
		}
		if len(entry.Conditions) > 0 && star >= 1 && star <= 5 {
			return models.WeaponEngine{Level: star}, nil
		}
	}
	err = fmt.Errorf("engine info not found")
	return
}
