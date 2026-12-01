package com.controlehoras.app.worklog

fun dashboardJson(
    nextAction: String = "ENTRY",
    workload: Int = 480,
    logs: String = "",
    holiday: String = "null",
    configured: Boolean = true,
) = """{"success":true,"message":"ok","data":{"date":"2026-01-05","dailyWorkloadMinutes":$workload,""" +
    """"standardEntryTime":"08:30:00","standardExitTime":"17:30:00","lunchEnabled":true,"lunchDurationMinutes":60,""" +
    """"workDays":["MONDAY","TUESDAY"],"nextAction":"$nextAction","expectedExitAt":"2026-01-05T20:30:00Z",""" +
    """"workedMinutesToday":120,"pausedMinutesToday":10,"balanceMinutesToday":-5,"hourBankMinutes":90,""" +
    """"workLogs":[$logs],"scheduleConfigured":$configured,"holiday":$holiday,"workedOnHoliday":false}}"""
