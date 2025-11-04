/*
Building my own HTTP server in Golang
*/

package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	_ = net.Listen
	_ = os.Exit
)

/*
 1. Start listening for connection
 2. Return listener
 3. Wait and accept a request
 4. Return a connection interface
 5. Process the request
*/

type ServerFlags struct {
	directory string
}

type Server struct {
	listener net.Listener
	flags    ServerFlags
}

func (s *Server) Accept() net.Conn {
	conn, err := s.listener.Accept()
	if err != nil {
		fmt.Println("Error accepting connection: ", err.Error())
		os.Exit(1)
	}

	return conn
}

func (s *Server) Handle(c net.Conn) {
	// give conn.Read a place to store the data it reads. It won't automatically decide where to store it.
	connStore := make([]byte, 4096)

	_, err := c.Read(connStore)
	if err != nil {
		fmt.Println("Error reading from connection: ", err.Error())
		os.Exit(1)
	}

	/*
		GET / HTTP/1.1
		Host: 0.0.0.0:4221
		User-Agent: curl/8.7.1
		Accept: *
	*/
	requestData := string(connStore)
	/*
	 ["GET / HTTP/1.1", ...]
	*/
	requestParts := strings.Split(requestData, "\r\n")
	/*
	 ["GET", "/", "HTTP/1.1"]
	*/
	requestPath := strings.Split(requestParts[0], " ")
	/*
	 "/" - target page
	*/
	requestTargetPage := requestPath[1]
	requestMethod := requestPath[0]
	requestBody := requestParts[len(requestParts)-1]

	if requestMethod == "GET" && requestTargetPage == "/" {
		c.Write([]byte("HTTP/1.1 200 OK\r\n\r\n"))
		return
	}

	// Matches a resource within "echo" like "/echo/hi" where we could say "/hi" is a resource
	// This endpoint take a random path and return it back plaintext body content
	// e.g, /echo/{anything} -> /echo/potato
	if requestMethod == "GET" && strings.HasPrefix(requestTargetPage, "/echo/") {
		echoUrlValue := strings.Replace(requestTargetPage, "/echo/", "", 1)
		var echoResponse string = fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: %d\r\n\r\n%s", len(echoUrlValue), echoUrlValue)
		c.Write([]byte(echoResponse))
		return
	}

	if requestMethod == "GET" && strings.HasPrefix(requestTargetPage, "/user-agent") {
		userAgentHeader := requestParts[2]
		userAgent := strings.Trim(strings.Split(userAgentHeader, ":")[1], " ")

		var userAgentResponse string = fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: %d\r\n\r\n%s", len(userAgent), userAgent)
		c.Write([]byte(userAgentResponse))
		return
	}

	if strings.HasPrefix(requestTargetPage, "/files/") {
		if requestMethod == "GET" {
			filePathValue := strings.Replace(requestTargetPage, "/files/", "", 1)

			dir, err := os.ReadDir(s.flags.directory)
			if err != nil {
				c.Write([]byte("HTTP/1.1 404 Not Found\r\n\r\n"))
				return
			}

			for i := range dir {
				if dir[i].Name() == filePathValue {
					fileData, err := os.ReadFile(s.flags.directory + filePathValue)
					if err != nil {
						c.Write([]byte("HTTP/1.1 500 Server Error\r\n\r\n"))
						return
					}

					// What if the file can't be parsed as a string and instead it's an image?
					var filesResponse string = fmt.Sprintf(
						"HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: %d\r\n\r\n%s",
						len(fileData),
						string(fileData))

					c.Write([]byte(filesResponse))
					return
				}
			}
		} else if requestMethod == "POST" {
			fileName := strings.Replace(requestTargetPage, "/files/", "", 1)

			// If directory doesn't exist, throw not found
			_, err = os.ReadDir(s.flags.directory)
			if err != nil {
				fmt.Println("Dir don't exist in POST of files")
				c.Write([]byte("HTTP/1.1 404 Not Found\r\n\r\n"))
				return
			}

			// File name can only contain letters for now.
			isFileNameSafe, err := regexp.MatchString("([A-Z]|[a-z])", fileName)
			if err != nil {
				fmt.Println("File name is not safe")
				c.Write([]byte("HTTP/1.1 500 Server Error\r\n\r\n"))
				return
			}

			if !isFileNameSafe {
				c.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
				return
			}

			// We need a robust way to always find a key and get its value instead of assuming it's always going to be
			// on the same index
			contentLengthStartIndex := slices.IndexFunc(requestParts, func(c string) bool {
				return strings.HasPrefix(c, "Content-Length")
			})
			contentLengthVal := requestParts[contentLengthStartIndex]
			//   Content-Length: 67 -> ["Content-Length", "67]
			contentLength, err := strconv.Atoi(strings.Trim(strings.Split(contentLengthVal, ":")[1], " "))
			if err != nil {
				fmt.Println("Error in convertin content length", contentLengthVal)
				c.Write([]byte("HTTP/1.1 500 Server Error\r\n\r\n"))
				return
			}

			// "0" represents an octal value
			// 6 means read (4) + write (2).
			// owner (6), group (4), others (4)
			err = os.WriteFile(s.flags.directory+fileName, []byte(requestBody[:contentLength]), 0644)
			if err != nil {
				fmt.Println("Error in writing file")
				c.Write([]byte("HTTP/1.1 500 Server Error\r\n\r\n"))
				return

			}

			c.Write([]byte("HTTP/1.1 201 Created\r\n\r\n"))
			return
		}
	}

	c.Write([]byte("HTTP/1.1 404 Not Found\r\n\r\n"))

	// http response consists of status, headers, and optional body
	// the carriage return (CR) and line feed (LF) are used to tell parsing the response to
	// go back to the start of the line, then to next following line. So, it goes to first character, and then
	// x characters after that to reach the next line
	// The status line consists of the HTTP protocol version, the status code, and the status msg
	// The extra double \r\n are for the headers and the body. They don't exist, so they're absent
	// c.Write([]byte("HTTP/1.1 200 OK\r\n\r\n")) // funny thing, it just treat it as HTTP/0.9 the version that only returned the requested resource data
}

func (s *Server) ParseFlags() ServerFlags {
	filesDirFlag := flag.String("directory", "", "The files directory")

	flag.Parse()

	serverFlags := ServerFlags{directory: *filesDirFlag}

	return serverFlags
}

func main() {
	// .Listen creates a server and listen to requests from the provided port (4221)
	l, err := net.Listen("tcp", "0.0.0.0:4221")
	if err != nil {
		fmt.Println("Failed to bind to port 4221")
		os.Exit(1)
	}

	server := Server{}
	server.listener = l

	flags := server.ParseFlags()
	server.flags = flags

	// Close the connection after we handle it

	for {
		conn := server.Accept()
		// Using 'go' make whatever function we call runs concurrently in its own thread. Like async in JS, but here it's a whole thread instead of
		// a single thread.
		go func() {
			server.Handle(conn)
			conn.Close()
		}()
	}
}
