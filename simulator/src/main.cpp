#include "casino_sim/rng.hpp"

#include <algorithm>
#include <cmath>
#include <cstddef>
#include <cstdint>
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <iomanip>
#include <iostream>
#include <limits>
#include <sstream>
#include <stdexcept>
#include <string>
#include <vector>

namespace {

using casino::WeightedSampler;
using casino::Xoshiro256ss;

class CliError : public std::runtime_error {
public:
    using std::runtime_error::runtime_error;
};

struct Options {
    std::string game;
    std::uint64_t rounds = 100000;
    long long stake = 100;
    std::uint64_t seed = 1;
    std::string out_path;
    std::string meta_path;

    // Slots: Cherry, Lemon, Bell, Bar, Seven, Diamond.
    std::vector<double> symbol_weights{32.0, 24.0, 18.0, 12.0, 8.0, 6.0};
    std::vector<long long> paytable{11, 17, 28, 55, 102, 250};

    // Roulette: red/black even-money, zero and straight-up numbers pay 35:1.
    std::string bet = "red";
    int number = 0;
    bool number_set = false;
    std::vector<double> color_weights{1.0, 1.0, 1.0};  // red, black, zero per pocket

    // Dice: categorical outcome weights for lose, push, win.
    std::vector<double> dice_weights{15.0, 6.0, 15.0};
    long long win_profit_pct = 95;
};

void print_usage(std::ostream& os) {
    os << "Usage: casino-sim <slots|roulette|dice> --out PATH [options]\n"
       << "\n"
       << "Common options:\n"
       << "  --rounds N          Number of rounds (default: 100000)\n"
       << "  --stake N           Stake per round in integer credits (default: 100)\n"
       << "  --seed N            Deterministic RNG seed (default: 1)\n"
       << "  --out PATH          CSV output path (required)\n"
       << "  --meta-out PATH     Optional JSON metadata output path\n"
       << "\n"
       << "Slots options:\n"
       << "  --symbol-weights S  Six comma-separated symbol weights\n"
       << "                      (default: 32,24,18,12,8,6)\n"
       << "  --paytable S        Six comma-separated gross payout multipliers\n"
       << "                      (default: 11,17,28,55,102,250)\n"
       << "\n"
       << "Roulette options:\n"
       << "  --bet NAME          red|black|zero|number (default: red)\n"
       << "  --number N          Pocket 0-36 for --bet number\n"
       << "  --color-weights S   Per-pocket weights for red,black,zero\n"
       << "                      (default: 1,1,1)\n"
       << "\n"
       << "Dice options:\n"
       << "  --outcome-weights S Weights for lose,push,win (default: 15,6,15)\n"
       << "  --win-profit-pct P  Profit percent on a win (default: 95 -> 1.95x return)\n"
       << "\n"
       << "CSV columns: round,stake,gross_payout,net,outcome\n";
}

std::string require_value(int& i, int argc, char** argv, const std::string& flag) {
    if (i + 1 >= argc) {
        throw CliError("missing value for " + flag);
    }
    return argv[++i];
}

std::uint64_t parse_u64(const std::string& text, const std::string& flag) {
    std::size_t pos = 0;
    try {
        const unsigned long long value = std::stoull(text, &pos, 10);
        if (pos != text.size()) {
            throw CliError("invalid integer for " + flag + ": " + text);
        }
        return static_cast<std::uint64_t>(value);
    } catch (const std::exception&) {
        throw CliError("invalid integer for " + flag + ": " + text);
    }
}

long long parse_ll(const std::string& text, const std::string& flag) {
    std::size_t pos = 0;
    try {
        const long long value = std::stoll(text, &pos, 10);
        if (pos != text.size()) {
            throw CliError("invalid integer for " + flag + ": " + text);
        }
        return value;
    } catch (const std::exception&) {
        throw CliError("invalid integer for " + flag + ": " + text);
    }
}

double parse_double(const std::string& text, const std::string& flag) {
    std::size_t pos = 0;
    try {
        const double value = std::stod(text, &pos);
        if (pos != text.size() || !std::isfinite(value)) {
            throw CliError("invalid number for " + flag + ": " + text);
        }
        return value;
    } catch (const std::exception&) {
        throw CliError("invalid number for " + flag + ": " + text);
    }
}

std::vector<double> parse_double_list(const std::string& text, const std::string& flag) {
    std::vector<double> values;
    std::stringstream stream(text);
    std::string item;
    while (std::getline(stream, item, ',')) {
        values.push_back(parse_double(item, flag));
    }
    if (!text.empty() && text.back() == ',') {
        throw CliError("empty item in " + flag + ": " + text);
    }
    return values;
}

std::vector<long long> parse_ll_list(const std::string& text, const std::string& flag) {
    std::vector<long long> values;
    std::stringstream stream(text);
    std::string item;
    while (std::getline(stream, item, ',')) {
        values.push_back(parse_ll(item, flag));
    }
    if (!text.empty() && text.back() == ',') {
        throw CliError("empty item in " + flag + ": " + text);
    }
    return values;
}

double sum_vector(const std::vector<double>& values) {
    double total = 0.0;
    for (double value : values) {
        total += value;
    }
    return total;
}

void ensure_parent_directory(const std::string& path) {
    const std::filesystem::path target(path);
    if (target.has_parent_path() && !target.parent_path().empty()) {
        std::filesystem::create_directories(target.parent_path());
    }
}

std::string json_escape(const std::string& input) {
    std::ostringstream out;
    for (const char c : input) {
        switch (c) {
            case '\\': out << "\\\\"; break;
            case '"': out << "\\\""; break;
            case '\n': out << "\\n"; break;
            case '\r': out << "\\r"; break;
            case '\t': out << "\\t"; break;
            default: out << c; break;
        }
    }
    return out.str();
}

template <typename T>
std::string join_json(const std::vector<T>& values) {
    std::ostringstream out;
    out << '[';
    for (std::size_t i = 0; i < values.size(); ++i) {
        if (i > 0) {
            out << ',';
        }
        out << values[i];
    }
    out << ']';
    return out.str();
}

bool is_red(int pocket) {
    switch (pocket) {
        case 1: case 3: case 5: case 7: case 9: case 12:
        case 14: case 16: case 18: case 19: case 21: case 23:
        case 25: case 27: case 30: case 32: case 34: case 36:
            return true;
        default:
            return false;
    }
}

std::string pocket_color(int pocket) {
    if (pocket == 0) {
        return "green";
    }
    return is_red(pocket) ? "red" : "black";
}

double roulette_pocket_weight(int pocket, const std::vector<double>& color_weights) {
    if (pocket == 0) {
        return color_weights[2];
    }
    return is_red(pocket) ? color_weights[0] : color_weights[1];
}

struct Theoretical {
    double rtp = 0.0;
    double payout_frequency = 0.0;
    double net_win_rate = 0.0;
};

Theoretical slots_theoretical(const Options& options) {
    const double total_weight = sum_vector(options.symbol_weights);
    Theoretical result;
    for (std::size_t i = 0; i < options.symbol_weights.size(); ++i) {
        const double p = options.symbol_weights[i] / total_weight;
        const double triple_probability = p * p * p;
        result.rtp += triple_probability * static_cast<double>(options.paytable[i]);
        if (options.paytable[i] > 0) {
            result.payout_frequency += triple_probability;
        }
        if (options.paytable[i] > 1) {
            result.net_win_rate += triple_probability;
        }
    }
    return result;
}

Theoretical roulette_theoretical(const Options& options) {
    const double total_weight =
        18.0 * options.color_weights[0] +
        18.0 * options.color_weights[1] +
        options.color_weights[2];

    double win_probability = 0.0;
    double gross_multiplier = 0.0;
    if (options.bet == "red") {
        win_probability = 18.0 * options.color_weights[0] / total_weight;
        gross_multiplier = 2.0;
    } else if (options.bet == "black") {
        win_probability = 18.0 * options.color_weights[1] / total_weight;
        gross_multiplier = 2.0;
    } else if (options.bet == "zero") {
        win_probability = options.color_weights[2] / total_weight;
        gross_multiplier = 36.0;
    } else {
        win_probability = roulette_pocket_weight(options.number, options.color_weights) / total_weight;
        gross_multiplier = 36.0;
    }

    Theoretical result;
    result.rtp = win_probability * gross_multiplier;
    result.payout_frequency = win_probability;
    result.net_win_rate = win_probability;
    return result;
}

Theoretical dice_theoretical(const Options& options) {
    const double total_weight = sum_vector(options.dice_weights);
    const long long win_profit = options.stake * options.win_profit_pct / 100;
    const long long win_gross = options.stake + win_profit;

    Theoretical result;
    result.rtp =
        (options.dice_weights[1] / total_weight) * 1.0 +
        (options.dice_weights[2] / total_weight) *
            (static_cast<double>(win_gross) / static_cast<double>(options.stake));
    result.payout_frequency = (options.dice_weights[1] + options.dice_weights[2]) / total_weight;
    result.net_win_rate = options.dice_weights[2] / total_weight;
    return result;
}

double slot_hit_probability(const Options& options) {
    const double total_weight = sum_vector(options.symbol_weights);
    double probability = 0.0;
    for (double weight : options.symbol_weights) {
        const double p = weight / total_weight;
        probability += p * p * p;
    }
    return probability;
}

std::string write_meta(
    const Options& options,
    const Theoretical& theoretical,
    long double total_gross,
    const std::string& parameters_json
) {
    std::ostringstream meta;
    meta << std::setprecision(15);
    meta << "{\n"
         << "  \"game\": \"" << json_escape(options.game) << "\",\n"
         << "  \"rounds\": " << options.rounds << ",\n"
         << "  \"seed\": " << options.seed << ",\n"
         << "  \"stake\": " << options.stake << ",\n"
         << "  \"theoretical_rtp\": " << theoretical.rtp << ",\n"
         << "  \"theoretical_house_edge\": " << (1.0 - theoretical.rtp) << ",\n"
         << "  \"theoretical_payout_frequency\": " << theoretical.payout_frequency << ",\n"
         << "  \"theoretical_net_win_rate\": " << theoretical.net_win_rate << ",\n"
         << "  \"parameters\": " << parameters_json << ",\n"
         << "  \"observed_total_gross_payout_from_simulator\": "
         << std::fixed << std::setprecision(0) << total_gross << ",\n"
         << "  \"output\": \"" << json_escape(options.out_path) << "\"\n"
         << "}\n";
    return meta.str();
}

void run_slots(
    const Options& options,
    Xoshiro256ss& rng,
    std::ofstream& out,
    Theoretical& theoretical,
    std::string& parameters_json
) {
    constexpr const char* symbols[] = {"cherry", "lemon", "bell", "bar", "seven", "diamond"};
    const WeightedSampler sampler(options.symbol_weights);
    theoretical = slots_theoretical(options);

    parameters_json = "{\"symbol_weights\":" + join_json(options.symbol_weights) +
                      ",\"paytable\":" + join_json(options.paytable) +
                      ",\"theoretical_triple_probability\":" +
                      std::to_string(slot_hit_probability(options)) + "}";

    long double total_gross = 0.0L;
    for (std::uint64_t round = 1; round <= options.rounds; ++round) {
        const std::size_t a = sampler.sample(rng.uniform());
        const std::size_t b = sampler.sample(rng.uniform());
        const std::size_t c = sampler.sample(rng.uniform());

        const long long gross =
            (a == b && b == c) ? options.stake * options.paytable[a] : 0LL;
        const long long net = gross - options.stake;
        total_gross += static_cast<long double>(gross);

        out << round << ',' << options.stake << ',' << gross << ',' << net << ','
            << symbols[a] << '-' << symbols[b] << '-' << symbols[c] << '\n';
    }

    const std::string meta = write_meta(options, theoretical, total_gross, parameters_json);
    if (!options.meta_path.empty()) {
        std::ofstream meta_out(options.meta_path);
        if (!meta_out) {
            throw std::runtime_error("could not open metadata output: " + options.meta_path);
        }
        meta_out << meta;
    }
    std::cout << "simulated game=slots rounds=" << options.rounds
              << " seed=" << options.seed << " stake=" << options.stake
              << " theoretical_rtp=" << std::setprecision(8) << theoretical.rtp
              << " output=" << options.out_path << '\n';
}

void run_roulette(
    const Options& options,
    Xoshiro256ss& rng,
    std::ofstream& out,
    Theoretical& theoretical,
    std::string& parameters_json
) {
    std::vector<double> pocket_weights(37, 0.0);
    for (int pocket = 0; pocket <= 36; ++pocket) {
        pocket_weights[static_cast<std::size_t>(pocket)] =
            roulette_pocket_weight(pocket, options.color_weights);
    }
    const WeightedSampler sampler(pocket_weights);
    theoretical = roulette_theoretical(options);

    parameters_json = "{\"bet\":\"" + json_escape(options.bet) + "\"";
    if (options.bet == "number") {
        parameters_json += ",\"number\":" + std::to_string(options.number);
    }
    parameters_json += ",\"color_weights\":" + join_json(options.color_weights) + "}";

    long double total_gross = 0.0L;
    for (std::uint64_t round = 1; round <= options.rounds; ++round) {
        const int pocket = static_cast<int>(sampler.sample(rng.uniform()));
        bool won = false;
        double gross_multiplier = 0.0;

        if (options.bet == "red") {
            won = is_red(pocket);
            gross_multiplier = 2.0;
        } else if (options.bet == "black") {
            won = pocket != 0 && !is_red(pocket);
            gross_multiplier = 2.0;
        } else if (options.bet == "zero") {
            won = pocket == 0;
            gross_multiplier = 36.0;
        } else {
            won = pocket == options.number;
            gross_multiplier = 36.0;
        }

        const long long gross = won ? static_cast<long long>(static_cast<double>(options.stake) * gross_multiplier) : 0LL;
        const long long net = gross - options.stake;
        total_gross += static_cast<long double>(gross);

        out << round << ',' << options.stake << ',' << gross << ',' << net << ','
            << pocket << ':' << pocket_color(pocket) << '\n';
    }

    const std::string meta = write_meta(options, theoretical, total_gross, parameters_json);
    if (!options.meta_path.empty()) {
        std::ofstream meta_out(options.meta_path);
        if (!meta_out) {
            throw std::runtime_error("could not open metadata output: " + options.meta_path);
        }
        meta_out << meta;
    }
    std::cout << "simulated game=roulette bet=" << options.bet
              << " rounds=" << options.rounds
              << " seed=" << options.seed << " stake=" << options.stake
              << " theoretical_rtp=" << std::setprecision(8) << theoretical.rtp
              << " output=" << options.out_path << '\n';
}

void run_dice(
    const Options& options,
    Xoshiro256ss& rng,
    std::ofstream& out,
    Theoretical& theoretical,
    std::string& parameters_json
) {
    constexpr const char* outcomes[] = {"LOW", "SEVEN", "HIGH"};
    const WeightedSampler sampler(options.dice_weights);
    theoretical = dice_theoretical(options);

    parameters_json = "{\"outcome_weights\":" + join_json(options.dice_weights) +
                      ",\"win_profit_pct\":" + std::to_string(options.win_profit_pct) + "}";

    const long long win_profit = options.stake * options.win_profit_pct / 100;
    const long long win_gross = options.stake + win_profit;
    const long long push_gross = options.stake;

    long double total_gross = 0.0L;
    for (std::uint64_t round = 1; round <= options.rounds; ++round) {
        const std::size_t outcome = sampler.sample(rng.uniform());
        long long gross = 0LL;
        if (outcome == 1) {
            gross = push_gross;
        } else if (outcome == 2) {
            gross = win_gross;
        }
        const long long net = gross - options.stake;
        total_gross += static_cast<long double>(gross);

        out << round << ',' << options.stake << ',' << gross << ',' << net << ','
            << outcomes[outcome] << '\n';
    }

    const std::string meta = write_meta(options, theoretical, total_gross, parameters_json);
    if (!options.meta_path.empty()) {
        std::ofstream meta_out(options.meta_path);
        if (!meta_out) {
            throw std::runtime_error("could not open metadata output: " + options.meta_path);
        }
        meta_out << meta;
    }
    std::cout << "simulated game=dice rounds=" << options.rounds
              << " seed=" << options.seed << " stake=" << options.stake
              << " theoretical_rtp=" << std::setprecision(8) << theoretical.rtp
              << " output=" << options.out_path << '\n';
}

Options parse_options(int argc, char** argv) {
    if (argc < 2) {
        throw CliError("missing game name");
    }
    Options options;
    options.game = argv[1];
    if (options.game != "slots" && options.game != "roulette" && options.game != "dice") {
        throw CliError("unknown game: " + options.game);
    }

    for (int i = 2; i < argc; ++i) {
        const std::string arg = argv[i];
        if (arg == "--help" || arg == "-h") {
            print_usage(std::cout);
            std::exit(0);
        } else if (arg == "--rounds") {
            options.rounds = parse_u64(require_value(i, argc, argv, arg), arg);
        } else if (arg == "--stake") {
            options.stake = parse_ll(require_value(i, argc, argv, arg), arg);
        } else if (arg == "--seed") {
            options.seed = parse_u64(require_value(i, argc, argv, arg), arg);
        } else if (arg == "--out") {
            options.out_path = require_value(i, argc, argv, arg);
        } else if (arg == "--meta-out") {
            options.meta_path = require_value(i, argc, argv, arg);
        } else if (arg == "--symbol-weights") {
            if (options.game != "slots") {
                throw CliError("--symbol-weights is only valid for slots");
            }
            options.symbol_weights = parse_double_list(require_value(i, argc, argv, arg), arg);
        } else if (arg == "--paytable") {
            if (options.game != "slots") {
                throw CliError("--paytable is only valid for slots");
            }
            options.paytable = parse_ll_list(require_value(i, argc, argv, arg), arg);
        } else if (arg == "--bet") {
            if (options.game != "roulette") {
                throw CliError("--bet is only valid for roulette");
            }
            options.bet = require_value(i, argc, argv, arg);
        } else if (arg == "--number") {
            if (options.game != "roulette") {
                throw CliError("--number is only valid for roulette");
            }
            options.number = static_cast<int>(parse_ll(require_value(i, argc, argv, arg), arg));
            options.number_set = true;
        } else if (arg == "--color-weights") {
            if (options.game != "roulette") {
                throw CliError("--color-weights is only valid for roulette");
            }
            options.color_weights = parse_double_list(require_value(i, argc, argv, arg), arg);
        } else if (arg == "--outcome-weights") {
            if (options.game != "dice") {
                throw CliError("--outcome-weights is only valid for dice");
            }
            options.dice_weights = parse_double_list(require_value(i, argc, argv, arg), arg);
        } else if (arg == "--win-profit-pct") {
            if (options.game != "dice") {
                throw CliError("--win-profit-pct is only valid for dice");
            }
            options.win_profit_pct = parse_ll(require_value(i, argc, argv, arg), arg);
        } else {
            throw CliError("unknown option: " + arg);
        }
    }

    if (options.out_path.empty()) {
        throw CliError("--out is required");
    }
    if (options.rounds == 0) {
        throw CliError("--rounds must be positive");
    }
    if (options.rounds > 1000000000ULL) {
        throw CliError("--rounds is capped at 1,000,000,000 for this research build");
    }
    if (options.stake <= 0) {
        throw CliError("--stake must be positive");
    }
    if (options.stake > 1000000000LL) {
        throw CliError("--stake is capped at 1,000,000,000");
    }

    if (options.game == "slots") {
        if (options.symbol_weights.size() != 6) {
            throw CliError("slots requires exactly 6 symbol weights");
        }
        if (options.paytable.size() != 6) {
            throw CliError("slots requires exactly 6 paytable multipliers");
        }
        if (sum_vector(options.symbol_weights) <= 0.0) {
            throw CliError("slot symbol weights must sum to a positive number");
        }
        for (double weight : options.symbol_weights) {
            if (weight < 0.0 || !std::isfinite(weight)) {
                throw CliError("slot symbol weights must be finite and non-negative");
            }
        }
        for (long long payout : options.paytable) {
            if (payout < 0) {
                throw CliError("slot paytable multipliers must be non-negative");
            }
            if (payout > 1000000LL) {
                throw CliError("slot paytable multipliers are capped at 1,000,000");
            }
        }
    } else if (options.game == "roulette") {
        if (options.bet != "red" && options.bet != "black" &&
            options.bet != "zero" && options.bet != "number") {
            throw CliError("--bet must be red, black, zero, or number");
        }
        if (options.color_weights.size() != 3) {
            throw CliError("roulette requires exactly 3 color weights");
        }
        if (sum_vector(options.color_weights) <= 0.0) {
            throw CliError("roulette color weights must sum to a positive number");
        }
        for (double weight : options.color_weights) {
            if (weight < 0.0 || !std::isfinite(weight)) {
                throw CliError("roulette color weights must be finite and non-negative");
            }
        }
        if (options.bet == "number") {
            if (!options.number_set) {
                throw CliError("--bet number requires --number N");
            }
            if (options.number < 0 || options.number > 36) {
                throw CliError("--number must be in 0..36");
            }
        }
    } else {
        if (options.dice_weights.size() != 3) {
            throw CliError("dice requires exactly 3 outcome weights (lose,push,win)");
        }
        if (sum_vector(options.dice_weights) <= 0.0) {
            throw CliError("dice outcome weights must sum to a positive number");
        }
        for (double weight : options.dice_weights) {
            if (weight < 0.0 || !std::isfinite(weight)) {
                throw CliError("dice outcome weights must be finite and non-negative");
            }
        }
        if (options.win_profit_pct < 0 || options.win_profit_pct > 1000) {
            throw CliError("--win-profit-pct must be in 0..1000");
        }
    }

    return options;
}

}  // namespace

int main(int argc, char** argv) {
    try {
        const Options options = parse_options(argc, argv);
        ensure_parent_directory(options.out_path);
        if (!options.meta_path.empty()) {
            ensure_parent_directory(options.meta_path);
        }

        std::ofstream out(options.out_path);
        if (!out) {
            throw std::runtime_error("could not open CSV output: " + options.out_path);
        }
        out << "round,stake,gross_payout,net,outcome\n";

        Xoshiro256ss rng(options.seed);
        Theoretical theoretical;
        std::string parameters_json;

        if (options.game == "slots") {
            run_slots(options, rng, out, theoretical, parameters_json);
        } else if (options.game == "roulette") {
            run_roulette(options, rng, out, theoretical, parameters_json);
        } else {
            run_dice(options, rng, out, theoretical, parameters_json);
        }

        if (!out) {
            throw std::runtime_error("failed while writing CSV output: " + options.out_path);
        }
        return 0;
    } catch (const CliError& error) {
        std::cerr << "error: " << error.what() << "\n\n";
        print_usage(std::cerr);
        return 2;
    } catch (const std::exception& error) {
        std::cerr << "error: " << error.what() << '\n';
        return 1;
    }
}
