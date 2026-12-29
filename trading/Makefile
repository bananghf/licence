CXXFLAGS ?= -O2
FLAGS = -std=c++17 -Wall -Wextra -Werror -pedantic
CORE = mt5/Aurum/Core.mqh

.PHONY: check sample
check: build/core-tests build/replay
	./build/core-tests
	python3 replay/test_replay.py build/replay -v

sample: build/replay
	./build/replay --sample

build/replay: replay/main.cpp $(CORE)
	@mkdir -p build
	$(CXX) $(CXXFLAGS) $(FLAGS) $< -o $@

build/core-tests: tests/core.cpp $(CORE)
	@mkdir -p build
	$(CXX) $(CXXFLAGS) $(FLAGS) $< -o $@
