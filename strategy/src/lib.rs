use serde::{Deserialize, Serialize};
use std::ffi::{CStr, CString};
use std::os::raw::c_char;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PoolData {
    pub chain: String,
    pub dex: String,
    pub pool_address: String,
    pub token_a_symbol: String,
    pub token_b_symbol: String,
    pub liquidity: f64,
    pub apr: f64,
    pub slippage: f64,
    pub volume_24h: f64,
    pub fee_24h: f64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct StrategyResult {
    pub pool: PoolData,
    pub score: f64,
    pub risk_level: String,
    pub mev_probability: f64,
    pub recommendation: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct StrategyInput {
    pub pools: Vec<PoolData>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct StrategyOutput {
    pub results: Vec<StrategyResult>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DeepAnalysisInput {
    pub pool_a: PoolData,
    pub pool_b: PoolData,
    pub leverage: f64,
    pub initial_capital: f64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProfitPoint {
    pub price_change: f64,
    pub pool_a_profit: f64,
    pub pool_b_profit: f64,
    pub net_profit: f64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DeepAnalysisOutput {
    pub pool_a: PoolSummary,
    pub pool_b: PoolSummary,
    pub leverage: f64,
    pub initial_capital: f64,
    pub gas_fee_estimate: f64,
    pub profit_curve: Vec<ProfitPoint>,
    pub breakeven_price_change: f64,
    pub max_profit_price_change: f64,
    pub max_loss_price_change: f64,
    pub risk_reward_ratio: f64,
    pub recommendation: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PoolSummary {
    pub name: String,
    pub dex: String,
    pub apr: f64,
    pub slippage: f64,
    pub liquidity: f64,
    pub projected_fee_apy: f64,
}

pub fn deep_analysis(input: &DeepAnalysisInput) -> DeepAnalysisOutput {
    let pool_a = summarize_pool(&input.pool_a);
    let pool_b = summarize_pool(&input.pool_b);
    
    let gas_fee = calculate_gas_fee(&input.pool_a.chain, input.leverage);
    
    let profit_curve = calculate_profit_curve(
        &input.pool_a,
        &input.pool_b,
        input.leverage,
        input.initial_capital,
        gas_fee,
    );
    
    let breakeven = find_breakeven(&profit_curve);
    let max_profit_point = find_max_profit(&profit_curve);
    let max_loss_point = find_max_loss(&profit_curve);
    
    let risk_reward = if max_loss_point.0 != 0.0 {
        (max_profit_point.1 / max_loss_point.1.abs()).min(10.0)
    } else {
        5.0
    };
    
    let recommendation = generate_deep_recommendation(
        &pool_a,
        &pool_b,
        risk_reward,
        breakeven,
    );
    
    DeepAnalysisOutput {
        pool_a,
        pool_b,
        leverage: input.leverage,
        initial_capital: input.initial_capital,
        gas_fee_estimate: gas_fee,
        profit_curve,
        breakeven_price_change: breakeven,
        max_profit_price_change: max_profit_point.0,
        max_loss_price_change: max_loss_point.0,
        risk_reward_ratio: risk_reward,
        recommendation,
    }
}

fn summarize_pool(pool: &PoolData) -> PoolSummary {
    let projected_apy = calculate_projected_apy(pool);
    PoolSummary {
        name: format!("{}-{}", pool.token_a_symbol, pool.token_b_symbol),
        dex: pool.dex.clone(),
        apr: pool.apr,
        slippage: pool.slippage,
        liquidity: pool.liquidity,
        projected_fee_apy: projected_apy,
    }
}

fn calculate_projected_apy(pool: &PoolData) -> f64 {
    if pool.liquidity <= 0.0 {
        return 0.0;
    }
    let daily_fee_rate = pool.fee_24h / pool.liquidity;
    daily_fee_rate * 365.0 * 100.0
}

fn calculate_gas_fee(chain: &str, leverage: f64) -> f64 {
    let base_gas = match chain.to_lowercase().as_str() {
        "ethereum" => 15.0,
        "arbitrum" => 2.0,
        "polygon" => 0.5,
        "solana" => 0.01,
        _ => 10.0,
    };
    base_gas * leverage * 1.5
}

fn calculate_profit_curve(
    pool_a: &PoolData,
    pool_b: &PoolData,
    leverage: f64,
    capital: f64,
    gas_fee: f64,
) -> Vec<ProfitPoint> {
    let mut curve = Vec::new();
    let price_changes = [-50.0, -40.0, -30.0, -20.0, -10.0, -5.0, 0.0, 5.0, 10.0, 20.0, 30.0, 40.0, 50.0];
    
    for price_change in price_changes.iter() {
        let pool_a_profit = calculate_single_pool_profit(pool_a, leverage, capital, *price_change);
        let pool_b_profit = calculate_single_pool_profit(pool_b, leverage, capital, *price_change);
        
        let fee_reward_a = calculate_fee_reward(pool_a, capital, *price_change);
        let fee_reward_b = calculate_fee_reward(pool_b, capital, *price_change);
        
        let total_profit = pool_a_profit + pool_b_profit + fee_reward_a + fee_reward_b - gas_fee;
        
        curve.push(ProfitPoint {
            price_change: *price_change,
            pool_a_profit: pool_a_profit + fee_reward_a,
            pool_b_profit: pool_b_profit + fee_reward_b,
            net_profit: total_profit,
        });
    }
    
    curve
}

fn calculate_single_pool_profit(
    pool: &PoolData,
    leverage: f64,
    capital: f64,
    price_change: f64,
) -> f64 {
    let position_value = capital * leverage;
    let price_factor = price_change / 100.0;
    
    let impermanent_loss = calculate_impermanent_loss(price_factor);
    
    let base_profit = position_value * price_factor * (1.0 - pool.slippage * 2.0);
    let il_adjusted_profit = base_profit * (1.0 - impermanent_loss);
    
    let liquidation_risk = if price_change < -40.0 && leverage > 2.0 {
        0.5
    } else if price_change < -30.0 && leverage > 3.0 {
        0.3
    } else {
        0.0
    };
    
    il_adjusted_profit * (1.0 - liquidation_risk)
}

fn calculate_impermanent_loss(price_factor: f64) -> f64 {
    let ratio = 1.0 + price_factor;
    if ratio <= 0.0 {
        return 1.0;
    }
    let sqrt_ratio = ratio.sqrt();
    1.0 - (2.0 * sqrt_ratio / (1.0 + ratio))
}

fn calculate_fee_reward(pool: &PoolData, capital: f64, price_change: f64) -> f64 {
    if pool.liquidity <= 0.0 {
        return 0.0;
    }
    let share = capital / pool.liquidity;
    let daily_fee = pool.fee_24h * share;
    let price_impact = 1.0 + price_change.abs() / 200.0;
    daily_fee * price_impact * 30.0
}

fn find_breakeven(curve: &[ProfitPoint]) -> f64 {
    for i in 1..curve.len() {
        if curve[i-1].net_profit < 0.0 && curve[i].net_profit >= 0.0 {
            let prev = &curve[i-1];
            let curr = &curve[i];
            if curr.net_profit - prev.net_profit != 0.0 {
                let ratio = -prev.net_profit / (curr.net_profit - prev.net_profit);
                return prev.price_change + (curr.price_change - prev.price_change) * ratio;
            }
        }
    }
    0.0
}

fn find_max_profit(curve: &[ProfitPoint]) -> (f64, f64) {
    let mut max_point = (0.0, f64::NEG_INFINITY);
    for point in curve {
        if point.net_profit > max_point.1 {
            max_point = (point.price_change, point.net_profit);
        }
    }
    if max_point.1.is_infinite() {
        (0.0, 0.0)
    } else {
        max_point
    }
}

fn find_max_loss(curve: &[ProfitPoint]) -> (f64, f64) {
    let mut min_point = (0.0, f64::INFINITY);
    for point in curve {
        if point.net_profit < min_point.1 {
            min_point = (point.price_change, point.net_profit);
        }
    }
    if min_point.1.is_infinite() {
        (0.0, 0.0)
    } else {
        min_point
    }
}

fn generate_deep_recommendation(
    pool_a: &PoolSummary,
    pool_b: &PoolSummary,
    risk_reward: f64,
    breakeven: f64,
) -> String {
    if risk_reward >= 3.0 && breakeven.abs() < 10.0 {
        format!(
            "STRONG BUY: {}/{} pair. Risk/Reward: {:.2}. Breakeven at {:.1}% price change.",
            pool_a.name, pool_b.name, risk_reward, breakeven
        )
    } else if risk_reward >= 2.0 {
        format!(
            "CAUTIOUS: {}/{} pair. Risk/Reward: {:.2}. Consider lower leverage.",
            pool_a.name, pool_b.name, risk_reward
        )
    } else {
        format!(
            "AVOID: {}/{} pair. Risk/Reward too low: {:.2}.",
            pool_a.name, pool_b.name, risk_reward
        )
    }
}

#[no_mangle]
pub extern "C" fn deep_analysis_ffi(input_json: *const c_char) -> *mut c_char {
    if input_json.is_null() {
        return CString::new("Error: null input").unwrap().into_raw();
    }

    let input_str = unsafe {
        match CStr::from_ptr(input_json).to_str() {
            Ok(s) => s,
            Err(_) => return CString::new("Error: invalid UTF-8").unwrap().into_raw(),
        }
    };

    let input: DeepAnalysisInput = match serde_json::from_str(input_str) {
        Ok(i) => i,
        Err(e) => {
            return CString::new(format!("Error: invalid JSON - {}", e))
                .unwrap()
                .into_raw()
        }
    };

    let output = deep_analysis(&input);

    match serde_json::to_string(&output) {
        Ok(s) => CString::new(s).unwrap().into_raw(),
        Err(e) => CString::new(format!("Error: serialization failed - {}", e))
            .unwrap()
            .into_raw(),
    }
}

pub fn calculate_strategy(input: &StrategyInput) -> StrategyOutput {
    let mut results: Vec<StrategyResult> = input
        .pools
        .iter()
        .map(|pool| evaluate_pool(pool))
        .collect();

    results.sort_by(|a, b| b.score.partial_cmp(&a.score).unwrap_or(std::cmp::Ordering::Equal));

    StrategyOutput { results }
}

fn evaluate_pool(pool: &PoolData) -> StrategyResult {
    let score = calculate_score(pool);
    let mev_probability = calculate_mev_probability(pool);
    let risk_level = determine_risk_level(mev_probability, pool.slippage);
    let recommendation = generate_recommendation(score, &risk_level, pool);

    StrategyResult {
        pool: pool.clone(),
        score,
        risk_level,
        mev_probability,
        recommendation,
    }
}

fn calculate_score(pool: &PoolData) -> f64 {
    let apr_score = pool.apr * 2.0;
    let liquidity_score = (pool.liquidity.ln() * 5.0).max(0.0);
    let volume_score = (pool.volume_24h / pool.liquidity) * 50.0;
    let fee_score = (pool.fee_24h / pool.liquidity) * 100.0;
    let slippage_penalty = pool.slippage * 100.0;

    let raw_score = apr_score + liquidity_score + volume_score + fee_score - slippage_penalty;

    (1.0 / (1.0 + (-raw_score / 50.0).exp())) * 100.0
}

fn calculate_mev_probability(pool: &PoolData) -> f64 {
    let slippage_factor = pool.slippage * 5.0;
    let volume_factor = (pool.volume_24h / pool.liquidity).min(1.0);
    let dex_factor = match pool.dex.as_str() {
        "UniswapV3" => 0.3,
        "UniswapV2" => 0.5,
        "Raydium" => 0.4,
        "Orca" => 0.35,
        "SushiSwap" => 0.45,
        _ => 0.4,
    };

    let base_probability = 0.1 + slippage_factor + volume_factor * 0.3 + dex_factor;

    base_probability.min(0.95)
}

fn determine_risk_level(mev_probability: f64, slippage: f64) -> String {
    let composite_risk = mev_probability * 0.7 + slippage * 0.3;

    if composite_risk < 0.2 {
        "LOW".to_string()
    } else if composite_risk < 0.4 {
        "MEDIUM".to_string()
    } else if composite_risk < 0.6 {
        "HIGH".to_string()
    } else {
        "EXTREME".to_string()
    }
}

fn generate_recommendation(score: f64, risk_level: &str, pool: &PoolData) -> String {
    if score >= 80.0 && risk_level == "LOW" {
        format!("EXCELLENT opportunity: {}-{} on {}. High yield with minimal risk.", 
            pool.token_a_symbol, pool.token_b_symbol, pool.dex)
    } else if score >= 70.0 {
        format!("GOOD opportunity: {}-{} on {}. Consider position sizing.", 
            pool.token_a_symbol, pool.token_b_symbol, pool.dex)
    } else if score >= 50.0 {
        format!("MODERATE: {}-{} on {}. Monitor closely before entering.", 
            pool.token_a_symbol, pool.token_b_symbol, pool.dex)
    } else if risk_level == "EXTREME" || risk_level == "HIGH" {
        format!("CAUTION: {}-{} on {}. High MEV risk detected.", 
            pool.token_a_symbol, pool.token_b_symbol, pool.dex)
    } else {
        format!("BELOW THRESHOLD: {}-{} on {}. Not recommended.", 
            pool.token_a_symbol, pool.token_b_symbol, pool.dex)
    }
}

#[no_mangle]
pub extern "C" fn evaluate_strategy(input_json: *const c_char) -> *mut c_char {
    if input_json.is_null() {
        return CString::new("Error: null input").unwrap().into_raw();
    }

    let input_str = unsafe {
        match CStr::from_ptr(input_json).to_str() {
            Ok(s) => s,
            Err(_) => return CString::new("Error: invalid UTF-8").unwrap().into_raw(),
        }
    };

    let input: StrategyInput = match serde_json::from_str(input_str) {
        Ok(i) => i,
        Err(e) => {
            return CString::new(format!("Error: invalid JSON - {}", e))
                .unwrap()
                .into_raw()
        }
    };

    let output = calculate_strategy(&input);

    match serde_json::to_string(&output) {
        Ok(s) => CString::new(s).unwrap().into_raw(),
        Err(e) => CString::new(format!("Error: serialization failed - {}", e))
            .unwrap()
            .into_raw(),
    }
}

#[no_mangle]
pub extern "C" fn free_string(s: *mut c_char) {
    if !s.is_null() {
        unsafe {
            let _ = CString::from_raw(s);
        }
    }
}
