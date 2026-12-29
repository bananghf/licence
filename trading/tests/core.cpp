#include "../mt5/Aurum/Core.mqh"
#include <cassert>
#include <iostream>
#include <limits>

static void signals()
{
    Candle bars[HISTORY];
    for (auto &bar : bars) bar = {100, 101, 99, 100};
    assert(Detect(bars).side == 0);
    bars[14] = {100, 104, 99, 101};
    assert(Detect(bars).side == 0); // wick and equality are not a breakout
    bars[14].close = 102;
    auto buy = Detect(bars);
    assert(buy.side == 1 && std::abs(buy.distance - 1.5 * 31 / 14) < 1e-12);
    bars[2].high = 103;
    assert(Detect(bars).side == 0);
    bars[14] = {97, 98, 96, 97};
    auto sell = Detect(bars);
    assert(sell.side == -1 && std::abs(sell.distance - 1.5 * 32 / 14) < 1e-12);
    bars[2].low = NAN;
    assert(Detect(bars).side == 0);
    assert(Tradable(0.15, 1) && !Tradable(0.151, 1));
    assert(!Tradable(-1, 1) && !Tradable(0, 0) && !Tradable(0, INFINITY));
}

static void limits()
{
    Guard g{};
    assert(Budget(g, 10000, 0, 0) == 0);
    Observe(g, 20250101, 10000);
    assert(Budget(g, 10000, 0, 0) == 60);
    assert(Budget(g, 10000, 155, 2) == 25);
    assert(Budget(g, 10000, 120, 3) == 0);
    assert(Budget(g, 10000, -1, 0) == 0);
    assert(Budget(g, 10000, NAN, 1) == 0);
    assert(Budget(g, 9820, 5, 1) == 15);
    Observe(g, 20250101, 9800);
    Observe(g, 20250101, 10000);
    assert(g.dailyStop && !g.hardStop && Budget(g, 10000, 0, 0) == 0);
    Observe(g, 20250102, 9600);
    assert(!g.dailyStop && !g.hardStop && Budget(g, 9600, 90, 2) == 10);
    Observe(g, 20250102, 9500);
    assert(!g.dailyStop && g.hardStop);
    Observe(g, 20250103, 12000);
    assert(g.hardStop && Budget(g, 12000, 0, 0) == 0);
    Guard high{};
    Observe(high, 20250101, 10000);
    Observe(high, 20250101, 11000);
    Observe(high, 20250101, 10450);
    assert(high.hardStop && !high.dailyStop);
    Guard stale{};
    Observe(stale, 20250102, 10000);
    Observe(stale, 20250101, 10000);
    assert(stale.hardStop);
    Guard bad{};
    Observe(bad, 20250101, std::numeric_limits<double>::quiet_NaN());
    assert(bad.hardStop);
}

static void sizing()
{
    assert(Lots(0.99, 100, 0.01, 0.01, 20) == 0);
    assert(Lots(100, 100, 0.01, 0, 20) == 0);
    assert(Lots(100, INFINITY, 0.01, 0.01, 20) == 0);
    assert(Lots(100, 100, 0.01, 0.01, 0.5) == 0.5);
    for (double step : {0.001, 0.01, 0.1, 0.25, 1.0}) {
        for (int i = 0; i < 10000; ++i) {
            double budget = i / 13.0;
            double lots = Lots(budget, 137.2, step, step, 4);
            assert(lots >= 0 && lots <= 4 && lots * 137.2 <= budget + 1e-9);
            assert(std::abs(lots / step - std::round(lots / step)) < 1e-9);
        }
    }
}

int main()
{
    signals();
    limits();
    sizing();
    std::cout << "Core: signals, drawdown, exposure and sizing OK\n";
}
