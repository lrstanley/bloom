// c
package app
#Port: int & >0 & <65536
name: "x-\(id)"
port: #Port | *8080
tags: [string]: string
if port > 1 { on: true }
