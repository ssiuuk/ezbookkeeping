package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

func insertPastScheduledTestTemplate(t *testing.T, env *sharedBookTestEnv, timezoneName string, startDate string, endDate string, skipDate string) *models.TransactionTemplate {
	location, err := time.LoadLocation(timezoneName)
	assert.Nil(t, err)

	createdTime := time.Date(2026, 12, 7, 15, 0, 0, 0, location)
	startTime, _ := time.ParseInLocation("2006-01-02", startDate, location)
	endTime, _ := time.ParseInLocation("2006-01-02 15:04:05", endDate+" 23:59:59", location)
	startUnixTime := startTime.Unix()
	endUnixTime := endTime.Unix()

	template := &models.TransactionTemplate{
		TemplateId:             uuid.Container.GenerateUuid(uuid.UUID_TYPE_TEMPLATE),
		Uid:                    env.bookId,
		TemplateType:           models.TRANSACTION_TEMPLATE_TYPE_SCHEDULE,
		Name:                   "Nursery",
		Type:                   models.TRANSACTION_TYPE_EXPENSE,
		CategoryId:             env.categoryId,
		AccountId:              env.usedAccountId,
		Amount:                 30000,
		Comment:                "monthly nursery",
		ScheduledFrequencyType: models.TRANSACTION_SCHEDULE_FREQUENCY_TYPE_MONTHLY,
		ScheduledFrequency:     "1",
		ScheduledStartTime:     &startUnixTime,
		ScheduledEndTime:       &endUnixTime,
		ScheduledAt:            utils.GetScheduledTransactionScheduledAt(createdTime.Unix(), location),
		ScheduledTimezoneName:  timezoneName,
		DisplayOrder:           1,
		CreatedUnixTime:        createdTime.Unix(),
	}

	if skipDate != "" {
		skipTime, _ := time.ParseInLocation("2006-01-02", skipDate, location)
		skipUnixTime := skipTime.Unix()
		template.ScheduledSkipTime = &skipUnixTime
	}

	_, err = datastore.Container.UserDataStore.Query(core.NewNullContext(), 0).Insert(template)
	assert.Nil(t, err)

	return template
}

func getPastScheduledTestDates(t *testing.T, env *sharedBookTestEnv, location *time.Location) []string {
	var dates []string

	for _, transaction := range getSharedBookTestTransactionList(t, env.ownerUid, env.bookId) {
		if transaction.Comment == "monthly nursery" {
			dates = append(dates, time.Unix(transaction.Time, 0).In(location).Format("2006-01-02"))
		}
	}

	return dates
}

func TestCreatePastScheduledTransactions_CreatesEveryPastMonthlyEntry(t *testing.T) {
	for _, timezoneName := range []string{"Europe/London", "Asia/Hong_Kong", "America/New_York"} {
		env := setupSharedBookWithMemberAccount(t)
		location, _ := time.LoadLocation(timezoneName)
		template := insertPastScheduledTestTemplate(t, env, timezoneName, "2026-07-01", "2026-12-31", "")
		now := time.Date(2026, 12, 7, 15, 0, 0, 0, location).Unix()

		created, err := services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), template, now, env.memberUid)
		assert.Nil(t, err)
		assert.Equal(t, 6, len(created), timezoneName)
		assert.ElementsMatch(t, []string{"2026-07-01", "2026-08-01", "2026-09-01", "2026-10-01", "2026-11-01", "2026-12-01"}, getPastScheduledTestDates(t, env, location), timezoneName)

		for _, transaction := range created {
			assert.Equal(t, template.TemplateId, transaction.SourceTemplateId)
			assert.Equal(t, env.memberUid, transaction.CreatedByUid)
			assert.Equal(t, int64(30000), transaction.Amount)
		}

		// saving the schedule again does not create the same entries twice
		created, err = services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), template, now, env.memberUid)
		assert.Nil(t, err)
		assert.Equal(t, 0, len(created))
	}
}

func TestCreatePastScheduledTransactions_KeepsSkipDateAndFutureEntries(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")

	// the entry of 1 Sep set up the repeat, and the entries from 1 Jan are left to the scheduled job
	template := insertPastScheduledTestTemplate(t, env, "Europe/London", "2026-07-01", "2027-06-30", "2026-09-01")
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, location).Unix()

	created, err := services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), template, now, env.memberUid)
	assert.Nil(t, err)
	assert.Equal(t, 5, len(created))
	assert.ElementsMatch(t, []string{"2026-07-01", "2026-08-01", "2026-10-01", "2026-11-01", "2026-12-01"}, getPastScheduledTestDates(t, env, location))
}

func TestCreatePastScheduledTransactions_LeavesTodayToTheScheduledJobUntilItsRun(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	template := insertPastScheduledTestTemplate(t, env, "Europe/London", "2026-12-01", "2026-12-31", "")

	// the job creates the entry of 1 Dec at midnight, so a schedule saved just before then does not create it
	created, err := services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), template, time.Date(2026, 11, 30, 23, 50, 0, 0, location).Unix(), env.memberUid)
	assert.Nil(t, err)
	assert.Equal(t, 0, len(created))

	created, err = services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), template, time.Date(2026, 12, 1, 0, 20, 0, 0, location).Unix(), env.memberUid)
	assert.Nil(t, err)
	assert.Equal(t, 1, len(created))
}

func TestTemplateCreateHandler_CreatesPastScheduledEntries(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	settings.Container.GetCurrentConfig().EnableScheduledTransaction = true
	location, _ := time.LoadLocation("Europe/London")

	frequencyType := models.TRANSACTION_SCHEDULE_FREQUENCY_TYPE_MONTHLY
	frequency := "1"
	timezoneName := "Europe/London"
	utcOffset := int16(0)
	startDate := time.Now().In(location).AddDate(0, -3, 0).Format("2006-01") + "-01"

	c := newSharedBookTestContext(http.MethodPost, "/api/v1/transaction/templates/add.json", &models.TransactionTemplateCreateRequest{
		TemplateType:               models.TRANSACTION_TEMPLATE_TYPE_SCHEDULE,
		Name:                       "Nursery",
		Type:                       models.TRANSACTION_TYPE_EXPENSE,
		CategoryId:                 env.categoryId,
		SourceAccountId:            env.usedAccountId,
		SourceAmount:               30000,
		Comment:                    "monthly nursery",
		ScheduledFrequencyType:     &frequencyType,
		ScheduledFrequency:         &frequency,
		ScheduledStartDate:         &startDate,
		ScheduledTimezoneName:      &timezoneName,
		ScheduledTimezoneUtcOffset: &utcOffset,
	}, env.memberUid, env.bookId)

	_, errResp := TransactionTemplates.TemplateCreateHandler(c)
	assert.Nil(t, errResp)

	// the first day of each of the last three months and of this month
	assert.Equal(t, 4, len(getPastScheduledTestDates(t, env, location)))
}
