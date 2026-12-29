#property version "1.00"
#property description "Aurum | XAUUSD M1 | Только тестер и учебный счет с хеджированием"

input bool EnableDemoOrders = false; // Разрешить заявки на демо / в тестере
input double CostPerLot = 7.0;       // Комиссия за полный оборот 1 лота в валюте счета
input double SlipPrice = 0.03;       // Резерв на проскальзывание за сторону, USD/унция

#include "Core.mqh"
#include "State.mqh"
#include "Broker.mqh"

datetime lastBar = 0;
int signals = 0;
string status = "Жду новую минуту";

int OnInit()
{
   login = AccountInfoInteger(ACCOUNT_LOGIN);
   server = AccountInfoString(ACCOUNT_SERVER);
   if(!AllowedAccount() || (!MQLInfoInteger(MQL_TESTER) &&
      (login <= 0 || server == "" || !TerminalInfoInteger(TERMINAL_CONNECTED))))
   {
      Print("Aurum: нужен подключенный учебный счет DEMO с хеджированием или тестер.");
      return INIT_FAILED;
   }
   if(SymbolInfoString(_Symbol, SYMBOL_CURRENCY_BASE) != "XAU" ||
      SymbolInfoString(_Symbol, SYMBOL_CURRENCY_PROFIT) != "USD" ||
      !MathIsValidNumber(CostPerLot) || CostPerLot < 0 ||
      !MathIsValidNumber(SlipPrice) || SlipPrice < 0 || _Point <= 0)
   {
      Print("Aurum: проверьте спецификацию XAU/USD и параметры расходов.");
      return INIT_PARAMETERS_INCORRECT;
   }
   if(EnableDemoOrders)
   {
      for(int i = 0; i < PositionsTotal(); ++i)
      {
         if(PositionGetTicket(i) == 0) return INIT_FAILED;
         if(PositionGetInteger(POSITION_MAGIC) == MAGIC && !Ours())
         {
            Print("Aurum: возобновите контроль на исходном символе ", PositionGetString(POSITION_SYMBOL));
            return INIT_FAILED;
         }
      }
      if(!LoadSession())
      {
         Print("Aurum: состояние недоступно. Проверьте файл и другие экземпляры. Код ", GetLastError());
         return INIT_FAILED;
      }
      broker.SetExpertMagicNumber(MAGIC);
      broker.SetDeviationInPoints((ulong)MathCeil(SlipPrice/_Point));
      broker.SetAsyncMode(false);
      if(!broker.SetTypeFillingBySymbol(_Symbol)) return INIT_FAILED;
   }
   if(MQLInfoInteger(MQL_TESTER)) Print("Aurum: в тестере нет фильтра новостей.");
   return INIT_SUCCEEDED;
}

void OnDeinit(const int reason)
{
   if(stateFile != INVALID_HANDLE) FileClose(stateFile);
   Comment("");
}

void OnTrade()
{
   if(!EnableDemoOrders || !AllowedAccount()) return;
   MarkEquity(TimeCurrent(), AccountInfoDouble(ACCOUNT_EQUITY));
   ExitRequired(true);
}

// A wider lookup distinguishes a quiet minute from an empty calendar.
bool NewsClear(datetime now)
{
   if(MQLInfoInteger(MQL_TESTER)) return true;
   MqlCalendarValue events[];
   int n = CalendarValueHistory(events, now-86400, now+86400, NULL, "USD");
   if(n <= 0) return false;
   for(int i = 0; i < n; ++i)
   {
      bool near = MathAbs(events[i].time-now) <= 15*60;
      if(!near && DayKey(events[i].time) != DayKey(now)) continue;
      MqlCalendarEvent item;
      if(!CalendarEventById(events[i].event_id, item)) return false;
      if(item.importance == CALENDAR_IMPORTANCE_HIGH &&
         (near || item.time_mode != CALENDAR_TIMEMODE_DATETIME)) return false;
   }
   return true;
}

string Evaluate(datetime bar, datetime now)
{
   MqlRates rates[];
   if(CopyRates(_Symbol, PERIOD_M1, 1, HISTORY, rates) != HISTORY)
      return "Загрузка истории M1";
   Candle bars[];
   ArrayResize(bars, HISTORY);
   for(int i = 0; i < HISTORY; ++i)
   {
      if(rates[i].time != bar - (HISTORY-i)*60) return "Пропуск в истории M1";
      bars[i].open = rates[i].open;
      bars[i].high = rates[i].high;
      bars[i].low = rates[i].low;
      bars[i].close = rates[i].close;
   }
   Signal signal = Detect(bars);
   if(signal.side == 0) return "Нет пробоя";
   ++signals;
   if(!EnableDemoOrders) return signal.side > 0 ? "Сигнал BUY (наблюдение)" : "Сигнал SELL (наблюдение)";
   if(now - session.lastAttempt < COOLDOWN*60) return "Пауза между заявками";
   if(!CanSend()) return "Проверьте разрешение Algo Trading";
   if(!NewsClear(now)) return "Новости USD или недоступен календарь";
   return Enter(signal, bar);
}

void OnTick()
{
   if(!AllowedAccount()) return;
   datetime now = TimeCurrent();
   if(EnableDemoOrders)
   {
      MarkEquity(now, AccountInfoDouble(ACCOUNT_EQUITY));
      if(ExitRequired(lastBar == 0))
      {
         Comment("Aurum | СТОП: ", session.limits.hardStop ? "полная блокировка" : "дневной лимит / выход",
                 "\nПроверьте позиции и журнал. Разрешение торговли: ", CanSend());
         return;
      }
   }
   datetime bar = iTime(_Symbol, PERIOD_M1, 0);
   if(bar <= 0 || bar == lastBar) return;
   bool initial = lastBar == 0;
   lastBar = bar;
   if(!initial) status = Evaluate(bar, now);
   string mode = !EnableDemoOrders ? "НАБЛЮДЕНИЕ" : (MQLInfoInteger(MQL_TESTER) ? "ТЕСТЕР" : "DEMO");
   Comment("Aurum | ", mode, " | ", _Symbol, " M1\n", status,
           "\nСигналов с запуска: ", signals, " | Позиций на счете: ", PositionsTotal(),
           "\nСредства: ", DoubleToString(AccountInfoDouble(ACCOUNT_EQUITY), 2), " ",
           AccountInfoString(ACCOUNT_CURRENCY));
   if(status != "Нет пробоя") Print("Aurum ", mode, ": ", status);
}
