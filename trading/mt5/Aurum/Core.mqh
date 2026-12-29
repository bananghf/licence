#ifndef AURUM_CORE_MQH
#define AURUM_CORE_MQH

// Built by both MetaEditor and the offline C++ replay. No terminal state here.
#ifndef __MQL5__
#include <cmath>
inline double MathFloor(double x) { return std::floor(x); }
inline double MathCeil(double x) { return std::ceil(x); }
inline bool MathIsValidNumber(double x) { return std::isfinite(x); }
#endif

const int HISTORY = 15;
const int COOLDOWN = 3; // minutes
const double REWARD = 1.5;
const int MAX_POSITIONS = 3;
const double TRADE_RISK = 0.006;
const double TOTAL_RISK = 0.018;
const double DAILY_LIMIT = 0.02;
const double PEAK_LIMIT = 0.05;

struct Candle { double open, high, low, close; };
struct Signal { int side; double distance; };
struct Guard
{
   double peak, dayStart;
   int day;
   bool dailyStop, hardStop;
};

double Lower(double a, double b) { return a < b ? a : b; }
double Higher(double a, double b) { return a > b ? a : b; }

// Exactly 15 completed candles, oldest first. Exclude the signal candle
// from its own breakout range. Use simple mean true range, not Wilder ATR.
#ifdef __MQL5__
Signal Detect(const Candle &bars[])
#else
Signal Detect(const Candle *bars)
#endif
{
   Signal result = {0, 0.0};
   double upper = bars[2].high, lower = bars[2].low, sum = 0.0;
   for(int i = 0; i < HISTORY; ++i)
   {
      if(!MathIsValidNumber(bars[i].open) || !MathIsValidNumber(bars[i].close) ||
         !MathIsValidNumber(bars[i].high) || !MathIsValidNumber(bars[i].low) ||
         bars[i].low <= 0 || bars[i].high < Higher(bars[i].open, bars[i].close) ||
         bars[i].low > Lower(bars[i].open, bars[i].close))
         return result;
      if(i > 0)
         sum += Higher(bars[i].high, bars[i-1].close) - Lower(bars[i].low, bars[i-1].close);
      if(i >= 2 && i < HISTORY-1)
      {
         upper = Higher(upper, bars[i].high);
         lower = Lower(lower, bars[i].low);
      }
   }
   result.distance = 1.5 * sum / 14.0;
   double last = bars[HISTORY-1].close;
   result.side = last > upper ? 1 : (last < lower ? -1 : 0);
   return result;
}

bool Tradable(double spread, double distance)
{
   return MathIsValidNumber(spread) && MathIsValidNumber(distance) &&
          distance > 0 && spread >= 0 && spread <= distance * 0.15;
}

// Round in ticks, not decimal places. Discard floating-point noise at
// exact tick boundaries before rounding the protective distance up.
struct Levels { double stop, target; };
Levels Protection(const Signal &signal, double entry, double tick)
{
   double ticks = MathCeil(signal.distance/tick - 1e-8);
   Levels levels;
   levels.stop = entry - signal.side*ticks*tick;
   levels.target = entry + signal.side*MathCeil(ticks*REWARD)*tick;
   return levels;
}

// Day is YYYYMMDD in broker time. A daily recovery cannot undo a trip;
// a new day never clears a peak-equity stop.
void Observe(Guard &g, int day, double equity)
{
   if(day <= 0 || day < g.day || !MathIsValidNumber(equity) || equity <= 0)
   {
      g.hardStop = true;
      return;
   }
   if(day != g.day)
   {
      g.day = day;
      g.dayStart = equity;
      g.dailyStop = false;
   }
   g.peak = Higher(g.peak, equity);
   if(equity <= g.dayStart * (1.0 - DAILY_LIMIT)) g.dailyStop = true;
   if(equity <= g.peak * (1.0 - PEAK_LIMIT)) g.hardStop = true;
}

// Reserved = remaining loss from current marks to stops, not entry to stop.
double Budget(const Guard &g, double equity, double reserved, int positions)
{
   if(g.dailyStop || g.hardStop || g.day <= 0 || g.peak <= 0 || g.dayStart <= 0 ||
      !MathIsValidNumber(g.peak) || !MathIsValidNumber(g.dayStart) ||
      !MathIsValidNumber(equity) || !MathIsValidNumber(reserved) ||
      equity <= 0 || reserved < 0 || positions < 0 || positions >= MAX_POSITIONS)
      return 0.0;
   double floorEquity = Higher(g.dayStart * (1.0 - DAILY_LIMIT), g.peak * (1.0 - PEAK_LIMIT));
   double available = Lower(equity * TOTAL_RISK, equity - floorEquity) - reserved;
   return Higher(0.0, Lower(equity * TRADE_RISK, available));
}

double Lots(double budget, double lossPerLot, double minimum, double step, double maximum)
{
   if(!MathIsValidNumber(budget) || !MathIsValidNumber(lossPerLot) ||
      !MathIsValidNumber(minimum) || !MathIsValidNumber(step) || !MathIsValidNumber(maximum) ||
      budget <= 0 || lossPerLot <= 0 || minimum <= 0 || step <= 0 || maximum < minimum)
      return 0.0;
   double units = Lower(maximum, budget / lossPerLot) / step;
   double volume = MathFloor(units + 1e-10) * step;
   if(volume > maximum + 1e-12 || volume * lossPerLot > budget + 1e-10)
      volume -= step;
   return volume >= minimum && MathIsValidNumber(volume) ? volume : 0.0;
}

#endif
