cmake_minimum_required(VERSION 3.20)
project(casino_sim VERSION 0.1.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

add_executable(casino-sim src/main.cpp)
target_include_directories(casino-sim PRIVATE include)
target_compile_options(casino-sim PRIVATE -Wall -Wextra -Wpedantic)
