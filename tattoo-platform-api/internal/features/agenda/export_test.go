package agenda

var (
	// QueueReminders is the part of the tick that queues reminders, which leaves their mails waiting.
	QueueReminders = (*Service).queueReminders
	// SendReminder is what a reminder's job does, on a context of the test's.
	SendReminder = (*Service).sendReminder
	// SettleReminder is what the job does last.
	SettleReminder = (*Service).settleReminder
)
