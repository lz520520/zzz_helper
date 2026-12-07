package data

import (
	"fmt"
	"slices"
	"zzz_helper/modules/zzz/models"
)

type SAgentInfo []models.AgentInfo

func (this SAgentInfo) GetInfo(name string) (info models.AgentInfo, err error) {
	for _, agentInfo := range this {
		if agentInfo.Name == name || slices.Contains(agentInfo.Aliases, name) {
			info = agentInfo
			return
		}
	}
	err = fmt.Errorf("agent info not found")
	return
}
