# c
cmake_minimum_required(VERSION 3.20)
project(app LANGUAGES CXX)
set(SRC "${CMAKE_SOURCE_DIR}/main.cpp")
if(NOT WIN32 AND TRUE)
  add_executable(app ${SRC})
endif()
#[[ a
block ]]
