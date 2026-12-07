package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

const scheduledTransactionTestJobInterval = 15 * time.Minute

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

// an occurrence scheduled at 00:14 is created by the job run at 00:00, whose window is [00:00, 00:15)
func TestCreatePastScheduledTransactions_NonMidnightOccurrenceFollowsTheJobWindow(t *testing.T) {
	newTemplate := func(env *sharedBookTestEnv) *models.TransactionTemplate {
		template := insertPastScheduledTestTemplate(t, env, "UTC", "2026-12-01", "2026-12-31", "")
		template.ScheduledAt = 14
		_, err := datastore.Container.UserDataStore.Query(core.NewNullContext(), 0).ID(template.TemplateId).Cols("scheduled_at").Update(template)
		assert.Nil(t, err)
		return template
	}

	midnight := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	// the job run at 00:00 creates the 00:14 occurrence of a schedule which already existed
	env := setupSharedBookWithMemberAccount(t)
	newTemplate(env)
	assert.Nil(t, services.Transactions.CreateScheduledTransactions(core.NewNullContext(), midnight.Unix(), scheduledTransactionTestJobInterval))
	assert.Equal(t, []string{"2026-12-01"}, getPastScheduledTestDates(t, env, time.UTC))

	// the job run at 00:15 does not create it again
	assert.Nil(t, services.Transactions.CreateScheduledTransactions(core.NewNullContext(), midnight.Add(15*time.Minute).Unix(), scheduledTransactionTestJobInterval))
	assert.Equal(t, 1, len(getPastScheduledTestDates(t, env, time.UTC)))

	// a schedule saved at 00:10 has missed the run at 00:00, so it creates the occurrence itself, and the run at 00:15 does not repeat it
	env = setupSharedBookWithMemberAccount(t)
	template := newTemplate(env)
	created, err := services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), template, midnight.Add(10*time.Minute).Unix(), env.memberUid)
	assert.Nil(t, err)
	assert.Equal(t, 1, len(created))
	assert.Nil(t, services.Transactions.CreateScheduledTransactions(core.NewNullContext(), midnight.Add(15*time.Minute).Unix(), scheduledTransactionTestJobInterval))
	assert.Equal(t, []string{"2026-12-01"}, getPastScheduledTestDates(t, env, time.UTC))

	// a schedule saved at 23:59 the day before leaves it to the run at 00:00
	env = setupSharedBookWithMemberAccount(t)
	template = newTemplate(env)
	created, err = services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), template, midnight.Add(-time.Minute).Unix(), env.memberUid)
	assert.Nil(t, err)
	assert.Equal(t, 0, len(created))
	assert.Nil(t, services.Transactions.CreateScheduledTransactions(core.NewNullContext(), midnight.Unix(), scheduledTransactionTestJobInterval))
	assert.Equal(t, []string{"2026-12-01"}, getPastScheduledTestDates(t, env, time.UTC))
}

func TestCreatePastScheduledTransactions_CreatesMoreThanAThousandDailyEntries(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	template := insertPastScheduledTestTemplate(t, env, "UTC", "2023-01-01", "2026-12-31", "")
	template.ScheduledFrequencyType = models.TRANSACTION_SCHEDULE_FREQUENCY_TYPE_DAILY
	template.ScheduledFrequency = "0"

	created, err := services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), template, time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC).Unix(), env.memberUid)
	assert.Nil(t, err)

	// every day from 1 Jan 2023 to 7 Dec 2026
	assert.Equal(t, 1437, len(created))
	assert.Equal(t, "2023-01-01", time.Unix(utils.GetUnixTimeFromTransactionTime(created[0].TransactionTime), 0).In(time.UTC).Format("2006-01-02"))
	assert.Equal(t, "2026-12-07", time.Unix(utils.GetUnixTimeFromTransactionTime(created[len(created)-1].TransactionTime), 0).In(time.UTC).Format("2006-01-02"))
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

type pastScheduledTestRequest struct {
	bookId        int64
	categoryId    int64
	frequencyType models.TransactionScheduleFrequencyType
	frequency     string
	startDate     string
	tagIds        []string
}

func newPastScheduledTestCreateRequest(env *sharedBookTestEnv, req pastScheduledTestRequest) *models.TransactionTemplateCreateRequest {
	timezoneName := "Europe/London"
	utcOffset := int16(0)

	return &models.TransactionTemplateCreateRequest{
		TemplateType:               models.TRANSACTION_TEMPLATE_TYPE_SCHEDULE,
		Name:                       "Nursery",
		Type:                       models.TRANSACTION_TYPE_EXPENSE,
		CategoryId:                 req.categoryId,
		SourceAccountId:            env.usedAccountId,
		SourceAmount:               30000,
		TagIds:                     req.tagIds,
		Comment:                    "monthly nursery",
		ScheduledFrequencyType:     &req.frequencyType,
		ScheduledFrequency:         &req.frequency,
		ScheduledStartDate:         &req.startDate,
		ScheduledTimezoneName:      &timezoneName,
		ScheduledTimezoneUtcOffset: &utcOffset,
	}
}

func createPastScheduledTestTemplate(t *testing.T, env *sharedBookTestEnv, req pastScheduledTestRequest) int64 {
	settings.Container.GetCurrentConfig().EnableScheduledTransaction = true
	c := newSharedBookTestContext(http.MethodPost, "/api/v1/transaction/templates/add.json", newPastScheduledTestCreateRequest(env, req), env.memberUid, req.bookId)

	result, errResp := TransactionTemplates.TemplateCreateHandler(c)
	assert.Nil(t, errResp)

	return result.(*models.TransactionTemplateInfoResponse).Id
}

func modifyPastScheduledTestTemplate(env *sharedBookTestEnv, templateId int64, sourceBookId int64, req pastScheduledTestRequest) *errs.Error {
	createReq := newPastScheduledTestCreateRequest(env, req)
	c := newSharedBookTestContext(http.MethodPost, "/api/v1/transaction/templates/modify.json", &models.TransactionTemplateModifyRequest{
		Id:                         templateId,
		Name:                       createReq.Name,
		Type:                       createReq.Type,
		CategoryId:                 createReq.CategoryId,
		SourceAccountId:            createReq.SourceAccountId,
		SourceAmount:               createReq.SourceAmount,
		TagIds:                     createReq.TagIds,
		Comment:                    createReq.Comment,
		ScheduledFrequencyType:     createReq.ScheduledFrequencyType,
		ScheduledFrequency:         createReq.ScheduledFrequency,
		ScheduledStartDate:         createReq.ScheduledStartDate,
		ScheduledTimezoneName:      createReq.ScheduledTimezoneName,
		ScheduledTimezoneUtcOffset: createReq.ScheduledTimezoneUtcOffset,
		SourceBookId:               sourceBookId,
	}, env.memberUid, req.bookId)

	_, errResp := TransactionTemplates.TemplateModifyHandler(c)
	return errResp
}

// firstOfMonth returns the first day of the month some months before the current month in London
func firstOfMonth(monthsAgo int) string {
	location, _ := time.LoadLocation("Europe/London")
	now := time.Now().In(location)
	return time.Date(now.Year(), now.Month()-time.Month(monthsAgo), 1, 0, 0, 0, 0, location).Format("2006-01-02")
}

func monthlyPastScheduledTestRequest(env *sharedBookTestEnv, startDate string) pastScheduledTestRequest {
	return pastScheduledTestRequest{
		bookId:        env.bookId,
		categoryId:    env.categoryId,
		frequencyType: models.TRANSACTION_SCHEDULE_FREQUENCY_TYPE_MONTHLY,
		frequency:     "1",
		startDate:     startDate,
	}
}

func TestTemplateCreateHandler_CreatesPastScheduledEntriesWithTags(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	tagId := insertMoveBookTestTag(t, env.bookId, "Baby")

	req := monthlyPastScheduledTestRequest(env, firstOfMonth(3))
	req.tagIds = []string{utils.Int64ToString(tagId)}
	createPastScheduledTestTemplate(t, env, req)

	// the first day of each of the last three months and of this month
	assert.Equal(t, 4, len(getPastScheduledTestDates(t, env, location)))

	for _, transaction := range getSharedBookTestTransactionList(t, env.ownerUid, env.bookId) {
		if transaction.Comment == "monthly nursery" {
			assert.Equal(t, []string{utils.Int64ToString(tagId)}, transaction.TagIds)
		}
	}
}

func TestTemplateModifyHandler_StartDateMovedBackwardsCreatesOnlyTheNewPastEntries(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	templateId := createPastScheduledTestTemplate(t, env, monthlyPastScheduledTestRequest(env, firstOfMonth(3)))
	assert.Equal(t, 4, len(getPastScheduledTestDates(t, env, location)))

	assert.Nil(t, modifyPastScheduledTestTemplate(env, templateId, 0, monthlyPastScheduledTestRequest(env, firstOfMonth(6))))

	dates := getPastScheduledTestDates(t, env, location)
	assert.Equal(t, 7, len(dates))
	assert.ElementsMatch(t, []string{firstOfMonth(6), firstOfMonth(5), firstOfMonth(4), firstOfMonth(3), firstOfMonth(2), firstOfMonth(1), firstOfMonth(0)}, dates)
}

func TestTemplateModifyHandler_StartDateMovedForwardsCreatesNothing(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	templateId := createPastScheduledTestTemplate(t, env, monthlyPastScheduledTestRequest(env, firstOfMonth(3)))

	assert.Nil(t, modifyPastScheduledTestTemplate(env, templateId, 0, monthlyPastScheduledTestRequest(env, firstOfMonth(1))))

	// the entries already created stay, and none are added
	assert.Equal(t, 4, len(getPastScheduledTestDates(t, env, location)))
}

func TestTemplateModifyHandler_FrequencyChangedWithEarlierStartDate(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	templateId := createPastScheduledTestTemplate(t, env, monthlyPastScheduledTestRequest(env, firstOfMonth(3)))

	req := monthlyPastScheduledTestRequest(env, firstOfMonth(5))
	req.frequency = "15"
	assert.Nil(t, modifyPastScheduledTestTemplate(env, templateId, 0, req))

	// the entries on the 1st made by the old rule stay, and the 15th of each month from the new start date is added
	expected := []string{firstOfMonth(3), firstOfMonth(2), firstOfMonth(1), firstOfMonth(0)}

	for monthsAgo := 5; monthsAgo >= 0; monthsAgo-- {
		fifteenth := firstOfMonth(monthsAgo)[:8] + "15"

		if fifteenth <= time.Now().In(location).Format("2006-01-02") {
			expected = append(expected, fifteenth)
		}
	}

	assert.ElementsMatch(t, expected, getPastScheduledTestDates(t, env, location))
}

func TestTemplateModifyHandler_MovingToAnotherBookCreatesNoPastEntries(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	templateId := createPastScheduledTestTemplate(t, env, monthlyPastScheduledTestRequest(env, firstOfMonth(3)))
	personalParentCategoryId := insertSharedBookTestCategory(t, env.memberUid, models.LevelOneTransactionCategoryParentId, "Children")
	personalCategoryId := insertSharedBookTestCategory(t, env.memberUid, personalParentCategoryId, "Nursery")

	req := monthlyPastScheduledTestRequest(env, firstOfMonth(6))
	req.bookId = env.memberUid
	req.categoryId = personalCategoryId
	assert.Nil(t, modifyPastScheduledTestTemplate(env, templateId, env.bookId, req))

	for _, transaction := range getSharedBookTestTransactionList(t, env.memberUid, env.memberUid) {
		assert.NotEqual(t, "monthly nursery", transaction.Comment)
	}

	assert.Equal(t, 4, len(getPastScheduledTestDates(t, env, location)))
}

func TestTemplateModifyHandler_FailedPastEntriesKeepTheOldStartDateSoSavingAgainRetries(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	templateId := createPastScheduledTestTemplate(t, env, monthlyPastScheduledTestRequest(env, firstOfMonth(1)))
	assert.Equal(t, 2, len(getPastScheduledTestDates(t, env, location)))
	originalTemplate, err := services.TransactionTemplates.GetTemplateByTemplateId(core.NewNullContext(), env.bookId, templateId)
	assert.Nil(t, err)

	// entries cannot be added before a balance modification of their account, so the entry of four months ago fails
	balanceModification := &models.Transaction{
		TransactionId:   uuid.Container.GenerateUuid(uuid.UUID_TYPE_TRANSACTION),
		Uid:             env.bookId,
		Type:            models.TRANSACTION_DB_TYPE_MODIFY_BALANCE,
		AccountId:       env.usedAccountId,
		TransactionTime: utils.GetMinTransactionTimeFromUnixTime(time.Now().AddDate(0, -3, -20).Unix()),
	}
	_, err = datastore.Container.UserDataStore.Query(core.NewNullContext(), 0).Insert(balanceModification)
	assert.Nil(t, err)

	assert.NotNil(t, modifyPastScheduledTestTemplate(env, templateId, 0, monthlyPastScheduledTestRequest(env, firstOfMonth(4))))

	// none of the new entries were created, and the start date is unchanged
	assert.Equal(t, 2, len(getPastScheduledTestDates(t, env, location)))
	template, err := services.TransactionTemplates.GetTemplateByTemplateId(core.NewNullContext(), env.bookId, templateId)
	assert.Nil(t, err)
	assert.Equal(t, *originalTemplate.ScheduledStartTime, *template.ScheduledStartTime)

	_, err = datastore.Container.UserDataStore.Query(core.NewNullContext(), 0).ID(balanceModification.TransactionId).Cols("deleted").Update(&models.Transaction{Deleted: true})
	assert.Nil(t, err)

	// saving the same change again creates them
	assert.Nil(t, modifyPastScheduledTestTemplate(env, templateId, 0, monthlyPastScheduledTestRequest(env, firstOfMonth(4))))
	assert.Equal(t, 5, len(getPastScheduledTestDates(t, env, location)))
}

func TestTemplateCreateHandler_FailedPastEntriesRemoveTheNewTemplate(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	settings.Container.GetCurrentConfig().EnableScheduledTransaction = true

	balanceModification := &models.Transaction{
		TransactionId:   uuid.Container.GenerateUuid(uuid.UUID_TYPE_TRANSACTION),
		Uid:             env.bookId,
		Type:            models.TRANSACTION_DB_TYPE_MODIFY_BALANCE,
		AccountId:       env.usedAccountId,
		TransactionTime: utils.GetMinTransactionTimeFromUnixTime(time.Now().AddDate(0, -1, -20).Unix()),
	}
	_, err := datastore.Container.UserDataStore.Query(core.NewNullContext(), 0).Insert(balanceModification)
	assert.Nil(t, err)

	c := newSharedBookTestContext(http.MethodPost, "/api/v1/transaction/templates/add.json", newPastScheduledTestCreateRequest(env, monthlyPastScheduledTestRequest(env, firstOfMonth(3))), env.memberUid, env.bookId)
	_, errResp := TransactionTemplates.TemplateCreateHandler(c)
	assert.NotNil(t, errResp)

	assert.Equal(t, 0, len(getPastScheduledTestDates(t, env, location)))
	templates, err := services.TransactionTemplates.GetAllTemplatesByUid(core.NewNullContext(), env.bookId, models.TRANSACTION_TEMPLATE_TYPE_SCHEDULE)
	assert.Nil(t, err)
	assert.Equal(t, 0, len(templates))
}

func TestTemplateModifyHandler_SavingAgainAfterPastEntriesWereCreatedButTheTemplateWasNotSavedCreatesNoDuplicates(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	location, _ := time.LoadLocation("Europe/London")
	templateId := createPastScheduledTestTemplate(t, env, monthlyPastScheduledTestRequest(env, firstOfMonth(1)))
	assert.Equal(t, 2, len(getPastScheduledTestDates(t, env, location)))
	template, err := services.TransactionTemplates.GetTemplateByTemplateId(core.NewNullContext(), env.bookId, templateId)
	assert.Nil(t, err)

	// the past entries of the earlier start date are created first, then saving the template fails, so the old start date is kept
	earlierTemplate := *template
	earlierStartTime := firstOfMonthUnixTime(3)
	earlierTemplate.ScheduledStartTime = &earlierStartTime
	created, err := services.Transactions.CreatePastScheduledTransactions(core.NewNullContext(), &earlierTemplate, time.Now().Unix(), env.memberUid)
	assert.Nil(t, err)
	assert.Equal(t, 2, len(created))

	template, err = services.TransactionTemplates.GetTemplateByTemplateId(core.NewNullContext(), env.bookId, templateId)
	assert.Nil(t, err)
	assert.NotEqual(t, earlierStartTime, *template.ScheduledStartTime)

	// saving the same change again still creates the past entries, and skips the dates already created
	assert.Nil(t, modifyPastScheduledTestTemplate(env, templateId, 0, monthlyPastScheduledTestRequest(env, firstOfMonth(3))))
	assert.Equal(t, 4, len(getPastScheduledTestDates(t, env, location)))

	template, err = services.TransactionTemplates.GetTemplateByTemplateId(core.NewNullContext(), env.bookId, templateId)
	assert.Nil(t, err)
	assert.Equal(t, earlierStartTime, *template.ScheduledStartTime)
}

func TestTemplateCreateHandler_PastExpensesOfThisMonthCountTowardsBudgetAlerts(t *testing.T) {
	env := setupSharedBookWithMemberAccount(t)
	assert.Nil(t, datastore.Container.UserDataStore.SyncStructs(new(models.TransactionCategoryBudget), new(models.BudgetAlert)))
	settings.Container.GetCurrentConfig().EnableBudgetAlert = true
	defer func() {
		settings.Container.GetCurrentConfig().EnableBudgetAlert = false
	}()

	category, err := Transactions.transactionCategories.GetCategoryByCategoryId(core.NewNullContext(), env.bookId, env.categoryId)
	assert.Nil(t, err)

	_, err = datastore.Container.UserDataStore.Query(core.NewNullContext(), env.bookId).Insert(&models.TransactionCategoryBudget{
		Uid:        env.bookId,
		CategoryId: category.ParentCategoryId,
		Amount:     35000,
		Currency:   "USD",
	})
	assert.Nil(t, err)

	createPastScheduledTestTemplate(t, env, monthlyPastScheduledTestRequest(env, firstOfMonth(2)))

	// only the entry of this month counts, so 312.00 of the 350.00 budget is spent (the 80% warning), not 912.00
	var alerts []*models.BudgetAlertInfoResponse
	assert.Eventually(t, func() bool {
		alerts = getBudgetAlertTestList(t, env.ownerUid, env.bookId)
		return len(alerts) > 0
	}, 5*time.Second, 20*time.Millisecond)

	assert.Len(t, alerts, 1)
	assert.Equal(t, int32(80), alerts[0].Threshold)
	assert.Equal(t, int64(31200), alerts[0].Spent)
}

// firstOfMonthUnixTime returns the unix time of the first day of the month some months before the current month in London
func firstOfMonthUnixTime(monthsAgo int) int64 {
	location, _ := time.LoadLocation("Europe/London")
	now := time.Now().In(location)
	return time.Date(now.Year(), now.Month()-time.Month(monthsAgo), 1, 0, 0, 0, 0, location).Unix()
}
