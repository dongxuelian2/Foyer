package main

import (
	"errors"
	"fmt"
)

func launch(string, []string) error { return errors.New("测试环境没有 PotPlayer") }
func show(s string) error           { fmt.Println(s); return nil }
func pick(string) (string, error)   { return "", errors.New("测试环境请粘贴路径") }
func alert(s string)                { fmt.Println(s) }
