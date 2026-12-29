#include <Trade/Trade.mqh>

const long MAGIC = 27110601;
CTrade broker;
long login;
string server;

bool AllowedAccount()
{
   return (MQLInfoInteger(MQL_TESTER) ||
           (AccountInfoInteger(ACCOUNT_TRADE_MODE) == ACCOUNT_TRADE_MODE_DEMO &&
            AccountInfoInteger(ACCOUNT_LOGIN) == login && AccountInfoString(ACCOUNT_SERVER) == server)) &&
          AccountInfoInteger(ACCOUNT_MARGIN_MODE) == ACCOUNT_MARGIN_MODE_RETAIL_HEDGING;
}

bool CanSend()
{
   return EnableDemoOrders && AllowedAccount() && TerminalInfoInteger(TERMINAL_CONNECTED) &&
          TerminalInfoInteger(TERMINAL_TRADE_ALLOWED) && MQLInfoInteger(MQL_TRADE_ALLOWED) &&
          AccountInfoInteger(ACCOUNT_TRADE_ALLOWED) && AccountInfoInteger(ACCOUNT_TRADE_EXPERT);
}

bool Ours()
{
   return PositionGetInteger(POSITION_MAGIC) == MAGIC && PositionGetString(POSITION_SYMBOL) == _Symbol;
}

bool SupportsProtection()
{
   long modes, expiry;
   long required = SYMBOL_ORDER_MARKET | SYMBOL_ORDER_SL | SYMBOL_ORDER_TP;
   return SymbolInfoInteger(_Symbol, SYMBOL_ORDER_MODE, modes) && (modes & required) == required &&
          SymbolInfoInteger(_Symbol, SYMBOL_ORDER_GTC_MODE, expiry) && expiry != SYMBOL_ORDERS_DAILY;
}

// The deviation parameter is not a guarantee under market execution.
// Re-price the newest position from its actual fill on trade events.
bool FillWithinBudget()
{
   if(PositionGetInteger(POSITION_TIME) < session.lastAttempt) return true;
   bool buy = PositionGetInteger(POSITION_TYPE) == POSITION_TYPE_BUY;
   double stop = PositionGetDouble(POSITION_SL) + (buy ? -SlipPrice : SlipPrice);
   double volume = PositionGetDouble(POSITION_VOLUME);
   double entry = PositionGetDouble(POSITION_PRICE_OPEN);
   double pnl;
   return volume > 0 && entry > 0 && stop > 0 &&
          OrderCalcProfit(buy ? ORDER_TYPE_BUY : ORDER_TYPE_SELL, _Symbol, volume, entry, stop, pnl) &&
          MathIsValidNumber(pnl) && -pnl + volume*CostPerLot <= session.lastBudget + 1e-8;
}

// Never close by symbol: on a hedging account that can target a manual trade.
bool ExitRequired(bool checkFill = false)
{
   bool stopped = session.limits.hardStop || session.limits.dailyStop || storageFailure;
   bool found = false;
   for(int i = PositionsTotal()-1; i >= 0; --i)
   {
      ulong ticket = PositionGetTicket(i);
      if(ticket == 0) return true;
      if(!Ours()) continue;
      found = true;
      if(!session.limits.hardStop && (PositionGetDouble(POSITION_SL) <= 0 ||
         PositionGetDouble(POSITION_TP) <= 0 || (checkFill && !FillWithinBudget())))
      {
         Print("Aurum: защита или риск исполнения вне допуска #", ticket);
         session.limits.hardStop = true;
         session.flatten = true;
         stopped = true;
         SaveSession();
      }
      if((stopped || session.flatten) && CanSend())
      {
         if(!broker.PositionClose(ticket) || broker.ResultRetcode() != TRADE_RETCODE_DONE)
            Print("Aurum: повтор выхода на следующем тике #", ticket, ": ", broker.ResultRetcodeDescription());
      }
   }
   if(session.flatten && !found && !storageFailure)
   {
      session.flatten = false;
      SaveSession();
   }
   return stopped || session.flatten || storageFailure;
}

// Dedicated demo account. Any external exposure or pending order vetoes entry.
bool Exposure(int side, double &reserved, int &count)
{
   reserved = 0;
   count = PositionsTotal();
   if(OrdersTotal() != 0 || count >= MAX_POSITIONS) return false;
   for(int i = 0; i < count; ++i)
   {
      if(PositionGetTicket(i) == 0 || !Ours()) return false;
      int direction = PositionGetInteger(POSITION_TYPE) == POSITION_TYPE_BUY ? 1 : -1;
      if(direction != side || PositionGetDouble(POSITION_PROFIT) + PositionGetDouble(POSITION_SWAP) <= 0)
         return false;
      double volume = PositionGetDouble(POSITION_VOLUME);
      double mark = PositionGetDouble(POSITION_PRICE_CURRENT);
      double stop = PositionGetDouble(POSITION_SL);
      double pnl;
      ENUM_ORDER_TYPE type = direction == 1 ? ORDER_TYPE_BUY : ORDER_TYPE_SELL;
      if(stop <= 0 || volume <= 0 || mark <= 0 || direction * (mark-stop) <= 0 ||
         !OrderCalcProfit(type, _Symbol, volume, mark, stop - direction * SlipPrice, pnl) || pnl >= 0)
         return false;
      reserved += -pnl + volume * CostPerLot / 2;
   }
   return true;
}

string Enter(const Signal &signal, datetime bar)
{
   if(!SupportsProtection()) return "Контракт не поддерживает постоянные SL и TP";
   MqlTick quote;
   if(!SymbolInfoTick(_Symbol, quote) || quote.bid <= 0 || quote.time < bar || quote.time >= bar+60 ||
      !Tradable(quote.ask-quote.bid, signal.distance))
      return "Нет свежей цены или широкий спред";
   int count;
   double reserved;
   if(!Exposure(signal.side, reserved, count))
      return "Лимит позиций, встречная/убыточная позиция или чужая сделка";
   double equity = AccountInfoDouble(ACCOUNT_EQUITY);
   MarkEquity(quote.time, equity);
   double budget = Budget(session.limits, equity, reserved, count);
   if(budget <= 0 || session.flatten || storageFailure) return "Исчерпан бюджет риска";

   int side = signal.side;
   ENUM_ORDER_TYPE type = side > 0 ? ORDER_TYPE_BUY : ORDER_TYPE_SELL;
   double entry = side > 0 ? quote.ask : quote.bid;
   double tick = SymbolInfoDouble(_Symbol, SYMBOL_TRADE_TICK_SIZE);
   if(tick <= 0) return "Неизвестен шаг цены";
   double ticks = MathCeil(signal.distance/tick - 1e-8);
   double distance = ticks * tick;
   double sl = NormalizeDouble(entry - side*distance, _Digits);
   double tp = NormalizeDouble(entry + side*MathCeil(ticks*REWARD)*tick, _Digits);
   double minStop = SymbolInfoInteger(_Symbol, SYMBOL_TRADE_STOPS_LEVEL) * _Point;
   if(sl <= 0 || tp <= 0 || distance - (quote.ask-quote.bid) < minStop)
      return "Недопустимый стоп для этого контракта";

   // OrderCalcProfit accounts for the broker's contract and deposit currency.
   double minimum = SymbolInfoDouble(_Symbol, SYMBOL_VOLUME_MIN);
   double loss;
   if(minimum <= 0 || !OrderCalcProfit(type, _Symbol, minimum, entry + side*SlipPrice,
                                      sl - side*SlipPrice, loss) || loss >= 0)
      return "Нельзя рассчитать риск";
   double volume = Lots(budget, -loss/minimum + CostPerLot, minimum,
                        SymbolInfoDouble(_Symbol, SYMBOL_VOLUME_STEP),
                        SymbolInfoDouble(_Symbol, SYMBOL_VOLUME_MAX));
   if(volume <= 0) return "Даже минимальный лот превышает лимит";
   double margin;
   if(!OrderCalcMargin(type, _Symbol, volume, entry, margin) || margin <= 0 ||
      margin > AccountInfoDouble(ACCOUNT_MARGIN_FREE) * 0.5)
      return "Недостаточный запас маржи";

   if(!CanSend() || PositionsTotal() != count || OrdersTotal() != 0)
      return "Торговля выключена или позиции изменились";
   session.lastAttempt = quote.time; // also throttle rejected/ambiguous requests across restarts
   session.lastBudget = budget;
   if(!SaveSession() || !CanSend()) return "Отправка заблокирована";
   bool sent = broker.PositionOpen(_Symbol, type, volume, entry, sl, tp, "Aurum demo");
   uint code = broker.ResultRetcode();
   PrintFormat("Aurum M1 side=%d lots=%.8f entry=%f SL=%f TP=%f budget=%.2f retcode=%u %s",
               side, volume, entry, sl, tp, budget, code, broker.ResultRetcodeDescription());
   if(!sent || (code != TRADE_RETCODE_DONE && code != TRADE_RETCODE_DONE_PARTIAL))
      return "Нет подтверждения сделки, см. журнал";
   return side > 0 ? "Покупка исполнена" : "Продажа исполнена";
}
