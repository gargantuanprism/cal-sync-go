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
	"slices"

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
	List bool `default:"false"`
	DryRun bool `default:"false" arg:"--dry-run"`
	DeleteAll bool `default:"false" arg:"--delete-all"`
}

type idDbEntry struct {
	Public []string   `json:"public"`
	Internal []string `json:"internal"`
}

func pp(v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
}

func ppc(v any) {
	b, _ := json.Marshal(v)
	fmt.Println(string(b))
}

func deepCopyJSON(v any, rv any) {
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &rv)
}

func loadIdDb(fileName string) map[string]idDbEntry {
	rv := make(map[string]idDbEntry)

	if _, err := os.Stat(fileName); err == nil {
		data, _ := os.ReadFile(fileName)
		_ = json.Unmarshal(data, &rv)
	}
	
	return rv
}

func writeIdDb(fileName string, idDb map[string]idDbEntry) {
	data, _ := json.MarshalIndent(idDb, "", "  ")
	_ = os.WriteFile(fileName, data, 0644)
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
	eventId string,
	calId string,
	srv *calendar.Service,
	dryRun bool,
) {
	fmt.Printf("DELETE %s (%s)\n", eventId, calId)

	if dryRun {
		return
	}

	err := srv.Events.Delete(calId, eventId).Do()

	if err != nil {
		log.Fatalf("Unable to delete event: %v", err)
	}
}

// update public or private event, mutate rowObj
func updateEvent(
	idField string, 
	rowObj map[string]string,
	srv *calendar.Service,
	dryRun bool,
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
		fmt.Printf("CREATE %s %s %s (%s)\n", rowObj["date"], rowObj["title"], "", 
			idField)

		if dryRun {
			return rowObj
		}

		// eventId = uuid.NewString()
		eventResp, err := srv.Events.Insert(calId, eventBody).Do()
		if err != nil {
			log.Fatalf("Unable to create event: %v", err)
		}

		eventId = eventResp.Id

	// update event
	} else {
		fmt.Printf("UPDATE %s %s %s (%s)\n", rowObj["date"], rowObj["title"], 
			eventId, idField)

		if dryRun {
			return rowObj
		}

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
	idDb := loadIdDb("./db/iddb.json")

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

	if args.DeleteAll {
		for _, id := range idDb[args.Sheet].Internal {
			deleteEvent(id, getCalId("internalId"), calendarSrv, args.DryRun)
		}

		for _, id := range idDb[args.Sheet].Public {
			deleteEvent(id, getCalId("publicId"), calendarSrv, args.DryRun)
		}

		e := idDb[args.Sheet]
		e.Internal = make([]string, 0)
		e.Public = make([]string, 0)
		idDb[args.Sheet] = e

		writeIdDb("./db/iddb.json", idDb)

		return
	}

	// collect current rows as maps
	rowMaps := lo.Map(rows, func(row []string, _ int) map[string]string {
		return rowToMap(row)
	})

	if args.List {
		pp(rowMaps)
		return
	}

	idx, _ := f.GetSheetIndex(args.Sheet)
	f.SetActiveSheet(idx)

	if _, ok := idDb[args.Sheet]; !ok {
		idDb[args.Sheet] = idDbEntry{
			Internal: make([]string, 0),
			Public: make([]string, 0),
		}
	}

	curInternalIds := lo.Map(rowMaps, func(row map[string]string, _ int) string {
		return row["internalId"]
	})
	curPublicIds := lo.Map(rowMaps, func(row map[string]string, _ int) string {
		return row["publicId"]
	})

	// compare id diffs, delete missing
	internalDiff, _ := lo.Difference(idDb[args.Sheet].Internal, curInternalIds)
	for _, id := range internalDiff {
		deleteEvent(id, getCalId("internalId"), calendarSrv, args.DryRun)

		e := idDb[args.Sheet]
		e.Internal = lo.Without(e.Internal, id)
		idDb[args.Sheet] = e
	}

	publicDiff, _ := lo.Difference(idDb[args.Sheet].Public, curPublicIds)
	for _, id := range publicDiff {
		deleteEvent(id, getCalId("publicId"), calendarSrv, args.DryRun)

		e := idDb[args.Sheet]
		e.Public = lo.Without(e.Public, id)
		idDb[args.Sheet] = e
	}

	for i, rowObj := range rowMaps {

		// update internal calendar for all events
		rowObj = updateEvent("internalId", rowObj, calendarSrv, args.DryRun)

		if rowObj["eventType"] != "Internal/private" {
			rowObj = updateEvent("publicId", rowObj, calendarSrv, args.DryRun)
		}

		// set event id fields (+2 offset for headers)
		f.SetCellValue(args.Sheet, fmt.Sprintf("O%d", i + 2), 
			rowObj["internalId"])
		f.SetCellValue(args.Sheet, fmt.Sprintf("P%d", i + 2), 
			rowObj["publicId"])

		// gross
		e := idDb[args.Sheet]

		// write event ids to json
		if lo.IsNotEmpty(rowObj["internalId"]) && 
		!slices.Contains(e.Internal, rowObj["internalId"]) {
			e.Internal = append(e.Internal, rowObj["internalId"])
		}

		if lo.IsNotEmpty(rowObj["publicId"]) && 
		!slices.Contains(e.Public, rowObj["publicId"]) {
			e.Public = append(e.Public, rowObj["publicId"])
		}

		idDb[args.Sheet] = e
	}

	if !args.DryRun {
		writeIdDb("./db/iddb.json", idDb)
		f.Save()
	}
}

