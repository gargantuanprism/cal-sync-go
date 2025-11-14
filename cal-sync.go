package main

import (
	"fmt"
	"os"
	"context"
	"time"
	"log"
	"strconv"
	"strings"
	"encoding/json"

	"github.com/xuri/excelize/v2"
	"google.golang.org/api/calendar/v3"
	"google.golang.org/api/option"
	"github.com/samber/lo"
	"github.com/alexflint/go-arg"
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

var args struct {
	File string `arg:"positional"`
	Sheet string `arg:"positional"`
}

func pp(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func ppc(v any) {
	b, _ := json.Marshal(v)
	fmt.Println(string(b))
}

func GetCalendarService(credFile string) *calendar.Service {
	ctx := context.Background()
	srv, err := calendar.NewService(ctx, option.WithCredentialsFile(credFile))
	if err != nil {
		log.Fatalf("Unable to retrieve Calendar client: %v", err)
	}

	return srv
}

func getCalId(idField string) string {
	if idField == "internalId" {
		return os.Getenv("INTERNAL_CALENDAR_ID")
	}

	return os.Getenv("PUBLIC_CALENDAR_ID")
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

	return startObj, endObj
}

func deleteEvent(
	idField string, 
	rowObj map[string]string,
	srv *calendar.Service,
) {
	eventId := rowObj[idField]
	fmt.Printf("DELETE %s %s (%s)\n", rowObj["title"], eventId, idField)
	err := srv.Events.Delete(getCalId(idField), rowObj[idField]).Do()

	if err != nil {
		log.Fatalf("Unable to delete event: %v", err)
	}
}

// update public or private event, mutate rowObj
func updateEvent(
	idField string, 
	rowObj map[string]string,
	srv *calendar.Service,
) map[string]string {

	calId := getCalId(idField)
	eventId := rowObj[idField]
	startObj, endObj := getEventTimes(rowObj)

	location := rowObj["location"]
	if lo.IsEmpty(location) {
		location = os.Getenv("DEFAULT_LOCATION")
	}

	eventBody := &calendar.Event{
		Summary: fmt.Sprintf("[%s] %s", rowObj["eventType"], rowObj["title"]),
		Description: rowObj["desc"],
		Start: startObj,
		End: endObj,
	}

	// create event
	if lo.IsEmpty(eventId) {
		fmt.Printf("CREATE %s %s (%s)\n", rowObj["title"], "", idField)

		// eventId = uuid.NewString()
		eventResp, err := srv.Events.Insert(calId, eventBody).Do()
		if err != nil {
			log.Fatalf("Unable to create event: %v", err)
		}

		eventId = eventResp.Id

	// update event
	} else {
		fmt.Printf("UPDATE %s %s (%s)\n", rowObj["title"], eventId, idField)

		_, err := srv.Events.Update(calId, eventId, eventBody).Do()
		if err != nil {
			log.Fatalf("Unable to update event: %v", err)
		}
	}

	rowObj[idField] = eventId

	return rowObj
}

func main() {
	arg.MustParse(&args)

	calendarSrv := GetCalendarService(os.Getenv("KEY_FILE"))

	f, err := excelize.OpenFile(args.File)

	if err != nil {
		fmt.Println(err)
		return
	}

	defer func() {
		if err := f.Close(); err != nil {
			fmt.Println(err)
		}
	}()

	rows, err := f.GetRows(args.Sheet)
	rows = rows[1:]

	if err != nil {
		fmt.Println(err)
		return
	}

	idx, _ := f.GetSheetIndex(args.Sheet)
	f.SetActiveSheet(idx)

	rowIdx := 0
	for _, row := range rows {
		rowObj := rowToMap(row)

		// delete row from sheet, do not increment rowIdx
		if rowObj["status"] == "delete" {
			deleteEvent("internalId", rowObj, calendarSrv)

			if lo.IsNotEmpty(rowObj["publicId"]) {
				deleteEvent("publicId", rowObj, calendarSrv)
			}

			f.RemoveRow(args.Sheet, rowIdx + 2)
			continue
		}

		// update internal calendar for all events
		rowObj = updateEvent("internalId", rowObj, calendarSrv)

		if rowObj["eventType"] != "Internal/private" {
			rowObj = updateEvent("publicId", rowObj, calendarSrv)
		}

		// set event id fields (+2 offset for headers)
		f.SetCellValue(args.Sheet, fmt.Sprintf("O%d", rowIdx + 2), 
			rowObj["internalId"])
		f.SetCellValue(args.Sheet, fmt.Sprintf("P%d", rowIdx + 2), 
			rowObj["publicId"])

		rowIdx++
	}

	f.Save()
}

