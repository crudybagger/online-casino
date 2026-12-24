#pragma once

#include <algorithm>
#include <array>
#include <cmath>
#include <cstddef>
#include <cstdint>
#include <stdexcept>
#include <vector>

namespace casino {

// xoshiro256** seeded through splitmix64. Deterministic and fast, but this is
// a research RNG, not a certified production gambling RNG.
class Xoshiro256ss {
public:
    explicit Xoshiro256ss(std::uint64_t seed) {
        std::uint64_t x = seed;
        for (auto& word : state_) {
            word = splitmix64(x);
        }
        if ((state_[0] | state_[1] | state_[2] | state_[3]) == 0) {
            state_[0] = 0x9e3779b97f4a7c15ULL;
        }
    }

    std::uint64_t next() {
        const std::uint64_t result = rotl(state_[1] * 5ULL, 7) * 9ULL;
        const std::uint64_t t = state_[1] << 17;

        state_[2] ^= state_[0];
        state_[3] ^= state_[1];
        state_[1] ^= state_[2];
        state_[0] ^= state_[3];
        state_[2] ^= t;
        state_[3] = rotl(state_[3], 45);

        return result;
    }

    // Uniform double in [0, 1) using the top 53 bits.
    double uniform() {
        return static_cast<double>(next() >> 11) * 0x1.0p-53;
    }

private:
    std::array<std::uint64_t, 4> state_{};

    static std::uint64_t rotl(std::uint64_t x, int k) {
        return (x << k) | (x >> (64 - k));
    }

    static std::uint64_t splitmix64(std::uint64_t& x) {
        std::uint64_t z = (x += 0x9e3779b97f4a7c15ULL);
        z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9ULL;
        z = (z ^ (z >> 27)) * 0x94d049bb133111ebULL;
        return z ^ (z >> 31);
    }
};

// Samples an index from non-negative weights using an O(log n) prefix search.
// A supplied uniform draw makes the RNG call site explicit and reproducible.
class WeightedSampler {
public:
    explicit WeightedSampler(const std::vector<double>& weights)
        : cumulative_(weights.size(), 0.0), total_(0.0) {
        if (weights.empty()) {
            throw std::invalid_argument("weight vector must not be empty");
        }
        for (std::size_t i = 0; i < weights.size(); ++i) {
            if (!std::isfinite(weights[i]) || weights[i] < 0.0) {
                throw std::invalid_argument("weights must be finite and non-negative");
            }
            total_ += weights[i];
            cumulative_[i] = total_;
        }
        if (!(total_ > 0.0)) {
            throw std::invalid_argument("sum of weights must be positive");
        }
    }

    std::size_t sample(double u) const {
        const double target = u * total_;
        auto it = std::upper_bound(cumulative_.begin(), cumulative_.end(), target);
        if (it == cumulative_.end()) {
            return cumulative_.size() - 1;
        }
        return static_cast<std::size_t>(std::distance(cumulative_.begin(), it));
    }

private:
    std::vector<double> cumulative_;
    double total_;
};

}  // namespace casino
