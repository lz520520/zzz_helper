package models

import "fmt"

type SDriversInfo []DriverSetAttribute

func (this SDriversInfo) GetInfo(name string) (info DriverSetAttribute, err error) {
	for _, agentInfo := range this {
		if agentInfo.Name == name {
			info = agentInfo
			return
		}
	}
	err = fmt.Errorf("driver info not found")
	return
}
