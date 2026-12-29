#include "../mt5/Aurum/Core.mqh"

#include <algorithm>
#include <array>
#include <charconv>
#include <cstdint>
#include <fstream>
#include <iomanip>
#include <iostream>
#include <stdexcept>
#include <string>
#include <vector>

namespace {
using std::string;
using std::runtime_error;
constexpr double OZ = 100, FEE = 3.50, SLIP = .03; // per side: USD/lot, USD/oz
constexpr auto HEADER = "<DATE>\t<TIME>\t<OPEN>\t<HIGH>\t<LOW>\t<CLOSE>\t<TICKVOL>\t<VOL>\t<SPREAD>";

struct Bar {
    int day;
    long long minute;
    Candle bid;
    double spread;
};

int timestamp(const string &date, const string &time, long long &minute) {
    const string s = date + " " + time;
    if (date.size() != 10 || time.size() != 8 || s[4] != '.' || s[7] != '.' ||
        s[13] != ':' || s.substr(16) != ":00")
        throw runtime_error("ожидается YYYY.MM.DD HH:MM:00");
    auto pair = [&](int i) {
        if (s[i] < '0' || s[i] > '9' || s[i+1] < '0' || s[i+1] > '9')
            throw runtime_error("неверная дата или время");
        return 10 * (s[i] - '0') + s[i+1] - '0';
    };
    const int y = pair(0) * 100 + pair(2), m = pair(5), d = pair(8);
    const int h = pair(11), mm = pair(14);
    const bool leap = y % 4 == 0 && (y % 100 != 0 || y % 400 == 0);
    const int days[] = {31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31};
    if (y < 1970 || m < 1 || m > 12 || d < 1 || d > days[m-1] || h > 23 || mm > 59)
        throw runtime_error("несуществующая дата или время");
    const int a = y - 1;
    int serial = a * 365 + a / 4 - a / 100 + a / 400 + d;
    for (int i = 0; i < m-1; ++i) serial += days[i];
    minute = serial * 1440LL + h * 60 + mm;
    return y * 10000 + m * 100 + d;
}

double positive(const string &s) {
    const auto dot = s.find('.');
    if (s.empty() || s.find_first_not_of("0123456789.") != string::npos ||
        dot == 0 || dot == s.size()-1 || dot != s.rfind('.'))
        throw runtime_error("ожидается положительное десятичное число");
    double v = std::stod(s);
    if (!std::isfinite(v) || v <= 0) throw runtime_error("число должно быть положительным");
    return v;
}

std::uint64_t integer(const string &s) {
    std::uint64_t v{};
    auto end = s.data() + s.size();
    auto r = std::from_chars(s.data(), end, v);
    if (r.ec != std::errc{} || r.ptr != end) throw runtime_error("неверный объём или спред");
    return v;
}

Bar parse(const string &line, double point) {
    std::array<string, 9> fields;
    size_t pos = 0;
    for (auto &f : fields) {
        const auto tab = line.find('\t', pos);
        if ((tab == string::npos) != (&f == &fields.back()))
            throw runtime_error("требуется 9 столбцов TSV");
        f = line.substr(pos, tab - pos);
        pos = tab + 1;
    }
    Bar b{};
    b.day = timestamp(fields[0], fields[1], b.minute);
    b.bid = {positive(fields[2]), positive(fields[3]), positive(fields[4]), positive(fields[5])};
    const auto &c = b.bid;
    if (c.low > std::min(c.open, c.close) || c.high < std::max(c.open, c.close))
        throw runtime_error("противоречивые OHLC");
    integer(fields[6]);
    integer(fields[7]);
    b.spread = integer(fields[8]) * point;
    if (!std::isfinite(c.high + b.spread)) throw runtime_error("слишком большая котировка");
    return b;
}

struct Position {
    double entry, stop, target, lots;
};

class Replay {
    const double initial, point;
    double balance, spread = 0, fees = 0, maxDD = 0, maxPct = 0;
    Guard guard{};
    Candle history[HISTORY]{};
    std::vector<Position> book;
    long long previous = -1, lastFill = -1;
    int side = 0, day = 0, lastActive = 0, consecutive = 0;
    int bars = 0, days = 0, active = 0, gaps = 0, signals = 0, trades = 0, maxOpen = 0;
    int gap = 0, blocked = 0, wide = 0, wait = 0, reverse = 0, full = 0, losing = 0, small = 0;
    int sl = 0, tp = 0, safety = 0, eof = 0, daily = 0;

    double quote(double bid) const { return side > 0 ? bid : bid + spread; }
    double pnl(const Position &p, double exit) const {
        return side * (exit - p.entry) * OZ * p.lots;
    }
    double equity(double bid) const {
        double value = balance;
        for (const auto &p : book) value += pnl(p, quote(bid));
        return value;
    }
    void close(const Position &p, double price) {
        balance += pnl(p, price - side * SLIP) - FEE * p.lots;
        fees += FEE * p.lots;
    }
    void flatten(double bid, int &reason) {
        for (const auto &p : book) close(p, quote(bid));
        reason += static_cast<int>(book.size());
        book.clear();
    }
    void mark(double bid) {
        const double value = equity(bid);
        if (!std::isfinite(value)) throw runtime_error("переполнение equity");
        bool latched = guard.day == day && guard.dailyStop;
        Observe(guard, day, value);
        if (!latched && guard.dailyStop) ++daily;
        const double dd = guard.peak - value;
        maxDD = std::max(maxDD, dd);
        maxPct = std::max(maxPct, dd / guard.peak * 100);
        if (!book.empty() && (guard.dailyStop || guard.hardStop)) {
            flatten(bid, safety);
            mark(bid); // liquidation costs can trip the second guard
        }
    }

    // Between OHLC prints visit crossed levels in price order. At a discontinuous
    // open, stops execute at the new quote and targets never improve on their limit.
    void move(double bid, bool open = false) {
        const double q = quote(bid);
        while (!book.empty()) {
            auto next = book.end();
            bool stop = false;
            double level = 0;
            for (auto it = book.begin(); it != book.end(); ++it) {
                // A stop touched exactly on the tick may differ by a few binary ulps.
                const bool hit = side * (q - it->stop) <= point * 1e-7;
                if (!hit && side * (q - it->target) < -point * 1e-7) continue;
                const double price = hit ? it->stop : it->target;
                if (next == book.end() || (hit ? 1 : -1) * side * (price - level) > 0) {
                    next = it;
                    level = price;
                    stop = hit;
                }
            }
            if (next == book.end()) break;
            close(*next, open && stop ? q : level);
            ++(stop ? sl : tp);
            book.erase(next);
            if (!open) mark(level - (side < 0 ? spread : 0));
        }
        mark(bid);
    }

    void tryEntry(const Bar &b, Signal signal) {
        ++signals;
        if (consecutive < HISTORY) { ++gap; return; }
        if (guard.dailyStop || guard.hardStop) { ++blocked; return; }
        if (!Tradable(spread, signal.distance)) { ++wide; return; }
        if (b.minute - lastFill < COOLDOWN) { ++wait; return; }
        if (!book.empty() && side != signal.side) { ++reverse; return; }
        if (book.size() >= MAX_POSITIONS) { ++full; return; }

        side = signal.side;
        const double bid = b.bid.open, q = quote(bid);
        double reserved = 0;
        for (const auto &p : book) {
            if (pnl(p, q) <= 0) { ++losing; return; }
            reserved += ((side * (q - p.stop) + SLIP) * OZ + FEE) * p.lots;
        }
        const double entry = bid + (side > 0 ? spread : 0);
        const auto [stop, target] = Protection(signal, entry, point);
        const double distance = side * (entry - stop);
        const double budget = Budget(guard, equity(bid), reserved, static_cast<int>(book.size()));
        const double lots = Lots(budget, (distance + 2 * SLIP) * OZ + 2 * FEE, .01, .01, 100);
        if (lots == 0 || side * (q - stop) <= point * 1e-7 || std::min(stop, target) <= 0) {
            ++small;
            return;
        }
        book.push_back({entry + side * SLIP, stop, target, lots});
        balance -= FEE * lots;
        fees += FEE * lots;
        ++trades;
        maxOpen = std::max(maxOpen, static_cast<int>(book.size()));
        if (lastActive != day) { ++active; lastActive = day; }
        lastFill = b.minute;
        mark(bid);
    }

public:
    Replay(double equity, double tick) : initial(equity), point(tick), balance(equity) {}

    void feed(const Bar &b) {
        if (b.minute <= previous) throw runtime_error("время должно строго возрастать");
        if (previous != -1 && b.minute != previous + 1) { ++gaps; consecutive = 0; }
        previous = b.minute;
        if (day != b.day) { day = b.day; ++days; }
        spread = b.spread;
        const Candle &c = b.bid;
        move(c.open, true);
        if (bars >= HISTORY) {
            const Signal signal = Detect(history);
            if (signal.side) tryEntry(b, signal);
        }
        // All positions have the same side, so one adverse-first path suffices.
        move(side > 0 ? c.low : c.high);
        move(side > 0 ? c.high : c.low);
        move(c.close);
        std::move(history + 1, history + HISTORY, history);
        history[HISTORY-1] = c;
        ++bars;
        ++consecutive;
    }

    void finish() {
        if (!bars) throw runtime_error("нет баров");
        const double bid = history[HISTORY-1].close;
        flatten(bid, eof);
        mark(bid);
        std::cout << std::fixed << std::setprecision(2)
                  << "Бары M1: " << bars << ", разрывы: " << gaps << ", дней: " << days
                  << ", с входами: " << active << '\n'
                  << "Сигналы: " << signals << ", сделки: " << trades
                  << ", сделок/день: " << double(trades)/days
                  << ", сделок/активный день: " << (active ? double(trades)/active : 0)
                  << ", максимум позиций: " << maxOpen << '\n'
                  << "Пропуски: разрыв=" << gap << " защита=" << blocked << " спред=" << wide
                  << " пауза=" << wait << " разворот=" << reverse << " лимит=" << full
                  << " убыток=" << losing << " риск/уровни=" << small << '\n'
                  << "Выходы: SL=" << sl << " TP=" << tp << " защита=" << safety << " конец=" << eof << '\n'
                  << "Стопы: дневных=" << daily << " от пика=" << guard.hardStop << '\n'
                  << "USD: старт=" << initial << " итог=" << balance << " P&L нетто=" << balance - initial
                  << " (комиссия уже учтена: " << fees << ")\n"
                  << "Остаток риска на новый вход в конце: " << Budget(guard, balance, 0, 0) << " USD\n"
                  << "Макс. просадка equity: " << maxDD << " USD, " << std::setprecision(4) << maxPct << "%\n";
    }
};

void load(Replay &replay, const string &path, double point) {
    std::ifstream file(path);
    if (!file) throw runtime_error("не удалось открыть " + path);
    string line;
    int n = 0;
    while (std::getline(file, line)) {
        ++n;
        if (!line.empty() && line.back() == '\r') line.pop_back();
        if (n == 1) {
            if (line.compare(0, 3, "\xef\xbb\xbf") == 0) line.erase(0, 3);
            if (line != HEADER) throw runtime_error("неверный заголовок MT5 TSV");
        } else {
            try { replay.feed(parse(line, point)); }
            catch (const std::exception &e) { throw runtime_error("строка " + std::to_string(n) + ": " + e.what()); }
        }
    }
    if (!file.eof()) throw runtime_error("ошибка чтения файла");
}

void sample(Replay &replay, double point) {
    std::uint32_t seed = 73;
    auto draw = [&] { seed = 1664525u * seed + 1013904223u; return seed >> 16; };
    int price = 230000;
    for (int i = 0; i < 3 * 1440; ++i) {
        const int open = price;
        price += int(draw() % 61) - 30;
        const int high = std::max(open, price) + int(draw() % 18);
        const int low = std::min(open, price) - int(draw() % 18);
        replay.feed({20250106 + i / 1440, 10000 + i,
                     {open * point, high * point, low * point, price * point},
                     (4 + draw() % 6) * point});
    }
}
} // namespace

int main(int argc, char **argv) {
    try {
        string path;
        double equity = 10000, point = .01;
        for (int i = 1; i < argc; ++i) {
            const string arg = argv[i];
            if ((arg == "--equity" || arg == "--point") && i+1 < argc)
                (arg == "--equity" ? equity : point) = positive(argv[++i]);
            else if (path.empty() && !arg.empty() && (arg[0] != '-' || arg == "--sample"))
                path = arg;
            else throw runtime_error("неверный аргумент: " + arg);
        }
        if (path.empty()) throw runtime_error("укажите файл или --sample");
        Replay replay(equity, point);
        if (path == "--sample") {
            std::cout << "СИНТЕТИЧЕСКИЙ пример; это не история XAUUSD.\n";
            sample(replay, point);
        } else {
            load(replay, path, point);
        }
        replay.finish();
    } catch (const std::exception &e) {
        std::cerr << "Ошибка: " << e.what() << "\nИспользование: " << argv[0]
                  << " (--sample | файл.tsv) [--equity 10000] [--point 0.01]\n";
        return 1;
    }
}
