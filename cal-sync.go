package main

import (
	"fmt"
	"os"
	_ "context"
	"time"
	_ "log"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"google.golang.org/api/calendar/v3"
	_ "google.golang.org/api/option"
	"github.com/samber/lo"
	"github.com/google/uuid"
)

var COL_MAP = [...] string {
	"date",
	"start",
	"end",
	"title",
	"titleSize",
	"eventType",
	"org",
	"icon",
	"color",
	"desc",
	"location",
	"staff",
	"hidden",
	"status",
	"internalId",
	"publicId",
}

func GetCalendarService(credFile string) *calendar.Service {
	// ctx := context.Background()
	// srv, err := calendar.NewService(ctx, option.WithCredentialsFile(credFile))
	// if err != nil {
	// 	log.Fatalf("Unable to retrieve Calendar client: %v", err)
	// }

	return nil
}

func rowToMap(row []string) map[string]string {
	rv := make(map[string]string)

	for i, v := range row {
		rv[COL_MAP[i]] = v
	}

	return rv
}

func getEventTimes(
	rowObj map[string]string,
) (*calendar.EventDateTime, *calendar.EventDateTime) {

	startObj := &calendar.EventDateTime{
		TimeZone: os.Getenv("TZ"),
	}

	endObj := &calendar.EventDateTime{
		TimeZone: os.Getenv("TZ"),
	}
	_ = startObj
	_ = endObj

	startTime, _ := time.ParseInLocation(time.DateOnly, rowObj["date"], 
		time.Local)
	endTime, _ := time.ParseInLocation(time.DateOnly, rowObj["date"], time.Local)

	// all day
	if (lo.IsEmpty(rowObj["start"]) && lo.IsEmpty(rowObj["end"])) {
		startObj.Date = startTime.Format(time.DateOnly)
		endObj.Date = endTime.Format(time.DateOnly)

	// start and end times
	} else {
		if (lo.IsNotEmpty(rowObj["start"])) {
			sp := strings.Split(rowObj["start"], ":")
			hour, _ := strconv.Atoi(sp[0])
			minute, _ := strconv.Atoi(sp[1])
			startTime = startTime.Add(time.Duration(hour) * time.Hour + 
				time.Duration(minute) * time.Minute)
		}	

		if (lo.IsNotEmpty(rowObj["end"])) {
			sp := strings.Split(rowObj["end"], ":")
			hour, _ := strconv.Atoi(sp[0])
			minute, _ := strconv.Atoi(sp[1])
			endTime = endTime.Add(time.Duration(hour) * time.Hour + 
				time.Duration(minute) * time.Minute)

		// no end time, default 2hrs
		}	else {
			endTime = startTime.Add(time.Duration(2) * time.Hour)			
		}

		startObj.DateTime = startTime.Format(time.RFC3339)
		endObj.DateTime = endTime.Format(time.RFC3339)
	}

	fmt.Printf("%+v\n", startObj)
	fmt.Printf("%+v\n", endObj)

	return startObj, endObj
}

// update public or private event, mutate rowObj
func updateEvent(
	idField string, 
	rowObj map[string]string,
	srv *calendar.Service,
) map[string]string {

	calId := os.Getenv("PUBLIC_CALENDAR_ID")
	if idField == "internalId" {
		calId = os.Getenv("INTERNAL_CALENDAR_ID")
	}
	_ = calId

	eventId := rowObj[idField]

	startTime, endTime := getEventTimes(rowObj)
	_ = startTime
	_ = endTime

	// ev := &calendar.Event{
	// 	Summary: fmt.Sprintf("[%s] %s", rowObj["eventType"], rowObj["title"]),
	// 	Description: rowObj["desc"],
	// 	Start: &calendar.EventDateTime{
	// 		DateTime: rowObj["date"] + "T" + rowObj["start"],
	// 		TimeZone: "America/Los_Angeles",
	// 	},
	// 	End: &calendar.EventDateTime{
	// 		DateTime: rowObj["date"] + "T" + rowObj["end"],
	// 		TimeZone: "America/Los_Angeles",
	// 	},
	// }

	// fmt.Printf("%+v\n", ev)

	// create event
	if lo.IsEmpty(eventId) {
		eventId = uuid.NewString()
		fmt.Printf("(%s) creating %s\n", idField, rowObj["title"])

	// update event
	} else {
		fmt.Printf("(%s) updating %s\n", idField, rowObj["title"])
	}

	rowObj[idField] = eventId

	return rowObj
}

func main() {
	calendarSrv := GetCalendarService(os.Getenv("KEY_FILE"))

	f, err := excelize.OpenFile(os.Args[1])

	if err != nil {
		fmt.Println(err)
		return
	}

	defer func() {
		if err := f.Close(); err != nil {
			fmt.Println(err)
		}
	}()

	rows, err := f.GetRows("test")
	rows = rows[1:]

	if err != nil {
		fmt.Println(err)
		return
	}

	idx, _ := f.GetSheetIndex("test")
	f.SetActiveSheet(idx)

	for i, row := range rows {
		rowObj := rowToMap(row)

		// update internal calendar for all events
		rowObj = updateEvent("internalId", rowObj, calendarSrv)
		// fmt.Printf("%+v\n", rowObj)

		// set event id fields (+2 offset for headers)
		f.SetCellValue("test", fmt.Sprintf("O%d", i + 2), rowObj["internalId"])
		f.SetCellValue("test", fmt.Sprintf("P%d", i + 2), rowObj["publicId"])
	}

	// f.Save()
}

