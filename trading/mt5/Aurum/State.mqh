// Exclusive handle: one trading instance per demo account on this computer.
// The tester uses a fresh in-memory session for every pass.
struct Session
{
   int version;
   Guard limits;
   datetime lastAttempt;
   double lastBudget;
   bool flatten;
};

Session session;
int stateFile = INVALID_HANDLE;
bool storageFailure = false;

int DayKey(datetime stamp)
{
   MqlDateTime parts;
   if(!TimeToStruct(stamp, parts)) return 0;
   return parts.year * 10000 + parts.mon * 100 + parts.day;
}

bool SaveSession()
{
   if(MQLInfoInteger(MQL_TESTER)) return true;
   ResetLastError();
   if(stateFile != INVALID_HANDLE && FileSeek(stateFile, 0, SEEK_SET) &&
      FileWriteStruct(stateFile, session) == sizeof(session))
   {
      FileFlush(stateFile);
      if(GetLastError() == 0) return true;
   }
   Print("Aurum: ошибка сохранения состояния, блокировка и выход: ", GetLastError());
   storageFailure = true;
   session.limits.hardStop = true;
   session.flatten = true;
   return false;
}

bool LoadSession()
{
   ZeroMemory(session);
   session.version = 1;
   if(MQLInfoInteger(MQL_TESTER)) return true;
   string name = "Aurum-" + AccountInfoString(ACCOUNT_SERVER) + "-" +
                 IntegerToString(AccountInfoInteger(ACCOUNT_LOGIN)) + ".bin";
   bool exists = FileIsExist(name, FILE_COMMON);
   stateFile = FileOpen(name, FILE_READ | FILE_WRITE | FILE_BIN | FILE_COMMON);
   if(stateFile == INVALID_HANDLE) return false;
   if(!exists && FileSize(stateFile) == 0)
   {
      Observe(session.limits, DayKey(TimeCurrent()), AccountInfoDouble(ACCOUNT_EQUITY));
      return session.limits.day > 0 && SaveSession();
   }
   return FileSize(stateFile) == sizeof(session) &&
          FileReadStruct(stateFile, session) == sizeof(session) &&
          session.version == 1 && session.limits.day > 0 &&
          MathIsValidNumber(session.limits.peak) && MathIsValidNumber(session.limits.dayStart) &&
          session.limits.peak >= session.limits.dayStart && session.limits.dayStart > 0 &&
          session.lastAttempt >= 0 && MathIsValidNumber(session.lastBudget) &&
          (session.lastAttempt == 0 || session.lastBudget > 0);
}

void MarkEquity(datetime now, double equity)
{
   Guard before = session.limits;
   Observe(session.limits, DayKey(now), equity);
   if(before.day == session.limits.day && before.peak == session.limits.peak &&
      before.dailyStop == session.limits.dailyStop && before.hardStop == session.limits.hardStop)
      return;
   if(session.limits.dailyStop || session.limits.hardStop)
      session.flatten = true;
   SaveSession();
}
