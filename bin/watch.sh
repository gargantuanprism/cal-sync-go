#!/bin/bash

xls="$1"
cmd="env-cmd go run ./cal-sync.go"

date_cmd=date
which gdate >/dev/null
if [ $? -eq 0 ]; then
  date_cmd=gdate
fi

while true; do
  fswatch -1 "$xls"

  sheet=$($date_cmd +%Y-%m)
  echo $sheet
  $cmd "$xls" $sheet
  sleep 10
  
  sheet=$($date_cmd +%Y-%m -d '1 month')
  echo $sheet
  $cmd "$xls" $sheet
  sleep 10
done

