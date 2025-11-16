#!/bin/bash

xls="$1"
cmd="env-cmd go run ./cal-sync.go"

date_cmd=date
which gdate >/dev/null
if [ $? -eq 0 ]; then
  date_cmd=gdate
fi

watch_cmd="fswatch -1"
uname | grep -q 'Linux'
if [ $? -eq 0 ]; then
  watch_cmd="inotifywait"
fi

while true; do
  $watch_cmd "$xls"

  sheet=$($date_cmd +%Y-%m)
  echo $sheet
  $cmd "$xls" $sheet
  sleep 10
  
  sheet=$($date_cmd +%Y-%m -d '1 month')
  echo $sheet
  $cmd "$xls" $sheet
  sleep 10
done

