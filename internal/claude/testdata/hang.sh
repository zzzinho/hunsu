#!/bin/sh
# 하위 프로세스를 띄우고 그 PID 를 child.pid 에 적은 뒤 기다린다.
sleep 10 &
echo $! > child.pid
wait
