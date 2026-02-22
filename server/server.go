package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"path/filepath"

	"github.com/google/uuid"
)

type Session struct {
	SessionKey string `json:"session_key"`
}

func handleConnection(conn net.Conn) {
	defer conn.Close()

	// Генерация UUID и отправка клиенту
	sessionID := uuid.New().String()
	session := Session{SessionKey: sessionID}

	jsonData, err := json.Marshal(session)
	if err != nil {
		fmt.Fprintf(conn, "Failed to create session: %v\n", err)
		return
	}

	conn.Write(jsonData)
	conn.Write([]byte("\n")) // Разделитель

	// Определяем "корневую" директорию для этого клиента.
	// Для безопасности, все операции клиента будут ограничены этой директорией.
	clientRootPath, err := filepath.Abs("client_workspace/" + sessionID)
	if err != nil {
		fmt.Fprintf(conn, "{\"error\":\"Failed to determine client root path: %v\"}\n", err)
		return
	}
	err = os.MkdirAll(clientRootPath, 0755) // Создаем директорию, если её нет
	if err != nil {
		fmt.Fprintf(conn, "{\"error\":\"Failed to create client directory: %v\"}\n", err)
		return
	}
	fmt.Printf("Client %s workspace: %s\n", sessionID, clientRootPath)

	currentRelativePath := "/"
	currentAbsolutePath := clientRootPath


	// Обработка команд
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		commandLine := strings.TrimSpace(scanner.Text())
		if commandLine == "" {
			continue
		}
		parts := strings.Fields(commandLine)
		command := parts[0]
		args := parts[1:]

		switch command {
		case "ping":
			conn.Write([]byte("pong\n"))

		case "pwd":
			conn.Write([]byte(currentRelativePath + "\n"))

		case "ls":
			// Если есть аргумент, пытаемся ls для него, иначе для текущей директории
			targetPath := currentAbsolutePath
			if len(args) > 0 {
				tempTarget := filepath.Join(currentAbsolutePath, args[0])
				cleanedTarget, err := filepath.Abs(tempTarget)
				if err != nil {
					conn.Write([]byte(fmt.Sprintf("ls: error resolving path: %v\n", err)))
					continue
				}
				if !strings.HasPrefix(cleanedTarget, clientRootPath) {
					conn.Write([]byte("ls: permission denied (cannot access outside workspace)\n"))
					continue
				}
				targetPath = cleanedTarget
			}

			files, err := os.ReadDir(targetPath)
			if err != nil {
				conn.Write([]byte(fmt.Sprintf("ls: cannot access '%s': %v\n", targetPath, err)))
				continue
			}
			var output strings.Builder
			for _, file := range files {
				name := file.Name()
				if file.IsDir() {
					name += "/"
				}
				output.WriteString(name + "\n")
			}
			if output.Len() == 0 {
				conn.Write([]byte("\n"))
			} else {
				conn.Write([]byte(output.String()))
			}

		case "cd":
			if len(args) == 0 {
				conn.Write([]byte("cd: missing operand\n"))
				continue
			}
			targetDir := args[0]

			// Вычисляем новый предполагаемый абсолютный путь
			var newAbsolutePath string
			if filepath.IsAbs(targetDir) { // Если клиент ввел абсолютный путь (относительно его /)
				newAbsolutePath = filepath.Join(clientRootPath, targetDir)
			} else { // Относительный путь
				newAbsolutePath = filepath.Join(currentAbsolutePath, targetDir)
			}
			newAbsolutePath = filepath.Clean(newAbsolutePath) // Нормализуем путь (удаляем .., .)

			// Проверка безопасности: не вышли ли мы за пределы clientRootPath?
			if !strings.HasPrefix(newAbsolutePath, clientRootPath) {
				conn.Write([]byte("cd: permission denied (cannot go above workspace root)\n"))
				continue
			}

			// Проверяем, существует ли путь и является ли он директорией
			fileInfo, err := os.Stat(newAbsolutePath)
			if err != nil {
				conn.Write([]byte(fmt.Sprintf("cd: %s: %v\n", targetDir, err)))
				continue
			}
			if !fileInfo.IsDir() {
				conn.Write([]byte(fmt.Sprintf("cd: %s: Not a directory\n", targetDir)))
				continue
			}

			// Обновляем пути
			currentAbsolutePath = newAbsolutePath
			// Вычисляем новый относительный путь для отображения клиенту
			relPath, err := filepath.Rel(clientRootPath, currentAbsolutePath)
			if err != nil {
				fmt.Printf("Error calculating relative path: %v\n", err)
				currentRelativePath = "/ERROR"
			} else {
				if relPath == "." { // Если мы в корне
					currentRelativePath = "/"
				} else {
					currentRelativePath = "/" + relPath
				}
			}
			conn.Write([]byte(fmt.Sprintf("Changed directory to %s\n", currentRelativePath)))

		case "mkdir":
			if len(args) == 0 {
				conn.Write([]byte("mkdir: missing operand\n"))
				continue
			}
			dirName := args[0]
			newDirPath := filepath.Join(currentAbsolutePath, dirName)
			newDirPathClean := filepath.Clean(newDirPath)

			if !strings.HasPrefix(newDirPathClean, clientRootPath) {
				conn.Write([]byte(fmt.Sprintf("mkdir: permission denied for '%s'\n", dirName)))
				continue
			}

			// Проверяем, не пытаемся ли создать что-то, что уже существует или не является путем
			_, errStat := os.Stat(newDirPathClean)
			if errStat == nil {
				conn.Write([]byte(fmt.Sprintf("mkdir: cannot create directory '%s': File exists\n", dirName)))
				continue
			}
			if !os.IsNotExist(errStat) {
				conn.Write([]byte(fmt.Sprintf("mkdir: error checking path '%s': %v\n", dirName, errStat)))
				continue
			}

			err := os.Mkdir(newDirPathClean, 0755)
			if err != nil {
				conn.Write([]byte(fmt.Sprintf("mkdir: cannot create directory '%s': %v\n", dirName, err)))
				continue
			}
			conn.Write([]byte(fmt.Sprintf("Directory '%s' created\n", dirName)))

		default:
			conn.Write([]byte("Unknown command\n"))
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Printf("Connection error: %v\n", err)
	}
	fmt.Printf("Client %s disconnected.\n", sessionID)
}

func main() {
	if len(os.Args) != 2 {
		fmt.Println("Usage: server <port>")
		os.Exit(1)
	}
	port := os.Args[1]
	address := ":" + port

	// Создаем базовую директорию для всех клиентов, если её нет
	err := os.MkdirAll("client_workspace", 0755)
	if err != nil {
		fmt.Printf("Failed to create base client_workspace directory: %v\n", err)
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		panic(err)
	}
	defer listener.Close()

	fmt.Println("Server is listening on", port)

	for {
		conn, err := listener.Accept()
		if err != nil {
			fmt.Printf("Failed to accept connection: %v\n", err)
			continue
		}
		go handleConnection(conn)
	}
}
