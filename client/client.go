package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
)

type Session struct {
	SessionKey string `json:"session_key"`
}

func main() {
	if len(os.Args) != 3 {
		fmt.Println("Usage: client <ip> <port>")
		os.Exit(1)
	}
	ip := os.Args[1]
	port := os.Args[2]
	address := net.JoinHostPort(ip, port)

	conn, err := net.Dial("tcp", address)
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	// Получение UUID в JSON
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		panic(err)
	}

	var session Session
	err = json.Unmarshal([]byte(line), &session)
	if err != nil {
		fmt.Printf("Invalid session info: %v\n", err)
		return
	}
	fmt.Printf("Connected. Your session key is: %s (please save it)\n", session.SessionKey)

	// Ввод команд
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("Enter command: ")
		if !scanner.Scan() {
			break
		}
		cmd := scanner.Text()
		if cmd == "" {
			continue
		}
		conn.Write([]byte(cmd + "\n"))

		// Получаем ответ от сервера
		resp, err := reader.ReadString('\n')
		if err != nil {
			fmt.Printf("Server closed connection or error: %v\n", err)
			break
		}
		fmt.Printf("Server:\n%s", resp)
	}

	if err := scanner.Err(); err != nil {
		fmt.Printf("Error reading from input: %v\n", err)
	}
}
