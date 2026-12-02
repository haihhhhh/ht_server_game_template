package gamedata

import "fmt"

// ValidateGameplay 在发布新快照前检查道具与等级的关联，不让错误配置进入业务。
func (data Data) ValidateGameplay() error {
	if len(data.levels) < 2 {
		return fmt.Errorf("level table must include at least the starting and maximum levels")
	}
	if _, exists := data.Item(StarterExpItemID); !exists {
		return fmt.Errorf("item table is missing starter experience item %d", StarterExpItemID)
	}
	for index, level := range data.levels {
		if level.Level != int32(index+1) || level.Experience < 0 || level.Experience > 1000000000000 {
			return fmt.Errorf("levels must be consecutive starting at 1 and experience must be within range")
		}
		if index == 0 && level.Experience != 0 || index > 0 && level.Experience <= data.levels[index-1].Experience {
			return fmt.Errorf("starting experience must be zero and increase with each level")
		}
	}
	for id, item := range data.raw.TbItem.GetDataMap() {
		if id <= 0 || item.Experience <= 0 || item.Experience > data.MaxExperience() || item.MinLevel < 1 || int(item.MinLevel) > len(data.levels) {
			return fmt.Errorf("item %d has invalid experience or required level", id)
		}
	}
	return nil
}
